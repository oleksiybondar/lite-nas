package workers

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"lite-nas/shared/metrics"
	iostatparser "lite-nas/shared/parsers/zfs/iostat"
	listparser "lite-nas/shared/parsers/zfs/list"
	snapshotcomposer "lite-nas/shared/parsers/zfs/snapshot"
	statusparser "lite-nas/shared/parsers/zfs/status"
	sharedworkers "lite-nas/shared/workers"
)

var (
	// zpoolStatusArgs fetches topology and error breakdown for each pool.
	zpoolStatusArgs = []string{"status", "-P", "-L"}
	// zpoolListArgs fetches capacity/health values in stable numeric format.
	zpoolListArgs = []string{"list", "-H", "-p", "-o", strings.Join(listparser.DefaultHeaders, ",")}
	// zpoolIostatArgs streams one-second reports and skips the since-import average.
	zpoolIostatArgs = []string{"iostat", "-H", "-p", "-y", "-T", "u", "1"}

	// zpoolCommandTimeout bounds a one-shot command or the wait for a streamed report.
	zpoolCommandTimeout = 15 * time.Second
)

// PollingWorker periodically executes zpool commands and emits normalized ZFS snapshots.
type PollingWorker struct {
	zpoolPath string
	ticks     <-chan struct{}
	output    chan<- metrics.ZFSSnapshot
	errors    chan<- error
	iostat    *iostatSampler
}

// pollInput groups raw command outputs for one polling cycle.
type pollInput struct {
	statusOut string
	listOut   string
	iostatOut string
}

// NewPollingWorker creates a PollingWorker.
func NewPollingWorker(
	zpoolPath string,
	ticks <-chan struct{},
	output chan<- metrics.ZFSSnapshot,
	errors chan<- error,
) PollingWorker {
	return PollingWorker{
		zpoolPath: zpoolPath,
		ticks:     ticks,
		output:    output,
		errors:    errors,
		iostat:    &iostatSampler{},
	}
}

// sharedWorker binds service collection to the common polling lifecycle.
func (w PollingWorker) sharedWorker() sharedworkers.PollingWorker[metrics.ZFSSnapshot] {
	return sharedworkers.NewPollingWorker(w.ticks, w.output, w.errors, w.poll)
}

// Start launches the polling worker in a separate goroutine.
func (w PollingWorker) Start(ctx context.Context) {
	sharedworkers.NewBaseWorker(func(ctx context.Context) {
		defer w.iostat.stop()
		worker := w.sharedWorker()
		for worker.WaitNextPoll(ctx) {
			worker.PollAndSend(ctx)
		}
	}).Start(ctx)
}

// waitNextPoll blocks until the next tick, cancellation, or channel closure.
func (w PollingWorker) waitNextPoll(ctx context.Context) bool {
	return w.sharedWorker().WaitNextPoll(ctx)
}

// pollAndSend runs one service collection cycle and forwards its result.
func (w PollingWorker) pollAndSend(ctx context.Context) {
	w.sharedWorker().PollAndSend(ctx)
}

// poll collects raw command output and composes one normalized snapshot.
func (w PollingWorker) poll(ctx context.Context) (metrics.ZFSSnapshot, error) {
	input, err := w.collectPollInput(ctx)
	if err != nil {
		return metrics.ZFSSnapshot{}, err
	}

	return w.buildSnapshot(input)
}

// collectPollInput reads fresh status and capacity and consumes one complete I/O report.
func (w PollingWorker) collectPollInput(ctx context.Context) (pollInput, error) {
	statusOut, err := runZpoolCommand(ctx, w.zpoolPath, zpoolStatusArgs...)
	if err != nil {
		return pollInput{}, err
	}
	listOut, err := runZpoolCommand(ctx, w.zpoolPath, zpoolListArgs...)
	if err != nil {
		return pollInput{}, err
	}
	var iostatOut string
	if strings.TrimSpace(listOut) == "" {
		w.iostat.stop()
	} else {
		iostatOut, err = w.iostat.next(ctx, w.zpoolPath)
		if err != nil {
			return pollInput{}, err
		}
	}

	return pollInput{
		statusOut: statusOut,
		listOut:   listOut,
		iostatOut: iostatOut,
	}, nil
}

// buildSnapshot parses raw command outputs and composes the normalized snapshot.
func (w PollingWorker) buildSnapshot(input pollInput) (metrics.ZFSSnapshot, error) {
	statusDoc, _, err := statusparser.ParseZpoolStatus(input.statusOut, statusparser.ParseModeStrict)
	if err != nil {
		return metrics.ZFSSnapshot{}, err
	}
	usageByPool, err := listparser.Parse(input.listOut)
	if err != nil {
		return metrics.ZFSSnapshot{}, err
	}
	ioByPool, err := iostatparser.Parse(input.iostatOut)
	if err != nil {
		return metrics.ZFSSnapshot{}, err
	}

	return snapshotcomposer.Compose(time.Now(), statusDoc, usageByPool, ioByPool), nil
}

// runZpoolCommand executes one validated zpool command and returns stdout text.
func runZpoolCommand(ctx context.Context, zpoolPath string, args ...string) (string, error) {
	resolvedPath, err := validateZpoolPath(zpoolPath)
	if err != nil {
		return "", err
	}
	if err := validateZpoolArguments(args); err != nil {
		return "", err
	}

	cmdCtx, cancel := context.WithTimeout(ctx, zpoolCommandTimeout)
	defer cancel()

	// #nosec G204 -- resolvedPath is strictly validated by validateZpoolPath.
	cmd := exec.CommandContext(cmdCtx, resolvedPath, args...)
	output, err := cmd.Output()
	if err != nil {
		if cmdCtx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("zpool command timed out after %s: %s %s", zpoolCommandTimeout, resolvedPath, strings.Join(args, " "))
		}
		return "", fmt.Errorf("zpool command failed: %s %s: %w", resolvedPath, strings.Join(args, " "), err)
	}
	return string(output), nil
}

// validateZpoolArguments permits only the two one-shot polling commands.
func validateZpoolArguments(args []string) error {
	if slices.Equal(args, []string{"status", "-P", "-L"}) ||
		slices.Equal(args, zpoolListArgs) {
		return nil
	}
	return errors.New("unsupported zpool arguments")
}

// validateZpoolPath validates path shape and allowlist policy for zpool binary.
func validateZpoolPath(path string) (string, error) {
	cleanPath, err := validatePath(path)
	if err != nil {
		return "", err
	}

	if err := validateAllowedZpoolPath(cleanPath); err != nil {
		return "", err
	}

	return cleanPath, nil
}

// validatePath enforces generic executable path requirements for zpool.
func validatePath(path string) (string, error) {
	if path == "" {
		return "", errors.New("zpool path must not be empty")
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("zpool path must be absolute: %q", path)
	}

	cleanPath := filepath.Clean(path)
	if filepath.Base(cleanPath) != "zpool" {
		return "", fmt.Errorf("zpool path must point to zpool binary: %q", cleanPath)
	}

	if err := validatePathAccessible(cleanPath); err != nil {
		return "", err
	}
	return cleanPath, nil
}

// validatePathAccessible checks that path exists and resolves to a file.
func validatePathAccessible(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("zpool path is not accessible: %w", err)
	}
	if info.IsDir() {
		return fmt.Errorf("zpool path is a directory: %q", path)
	}
	return nil
}

// validateAllowedZpoolPath enforces service-specific zpool binary allowlist.
func validateAllowedZpoolPath(path string) error {
	allowedPaths := map[string]struct{}{
		"/sbin/zpool":     {},
		"/usr/sbin/zpool": {},
		"/usr/bin/zpool":  {},
	}
	if _, ok := allowedPaths[path]; !ok {
		return fmt.Errorf("zpool path is not allowed: %q", path)
	}

	return nil
}
