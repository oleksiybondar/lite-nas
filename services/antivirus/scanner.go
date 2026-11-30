package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"lite-nas/shared/mountinfo"
)

const (
	clamscanBinary = "/usr/bin/clamscan"
	maxScanOutput  = 256 * 1024
)

var errMountDisappeared = errors.New("mount identity changed or disappeared")

// scanStatus distinguishes a complete clean scan, malware, an incomplete
// scan, and cancellation. Only a complete exit status 0 is called clean.
type scanStatus string

const (
	scanClean      scanStatus = "clean"
	scanInfected   scanStatus = "infected"
	scanIncomplete scanStatus = "incomplete"
	scanCancelled  scanStatus = "cancelled"
)

// scanResult carries bounded scanner evidence for operational reporting.
type scanResult struct {
	mount    mountinfo.Record
	taskID   string
	eventID  string
	status   scanStatus
	evidence string
	err      error
}

// boundedOutput retains a limited prefix and records truncation without
// blocking the scanner process when its output exceeds the limit.
type boundedOutput struct {
	data      []byte
	truncated bool
}

func (out *boundedOutput) Write(chunk []byte) (int, error) {
	remaining := maxScanOutput - len(out.data)
	if remaining > 0 {
		out.data = append(out.data, chunk[:min(remaining, len(chunk))]...)
	}
	if len(chunk) > remaining {
		out.truncated = true
	}
	return len(chunk), nil
}

// liveMount verifies the mount ID and all relevant metadata immediately
// before a scan. The mount may still change while clamscan traverses it.
func liveMount(expected mountinfo.Record, hostPrefix string) error {
	current, err := readHostMounts(hostPrefix)
	if err != nil {
		return err
	}
	actual, exists := current[expected.ID]
	if !exists || actual != expected {
		return errMountDisappeared
	}
	containerPoint, err := hostPathInContainer(hostPrefix, expected.Point)
	if err != nil {
		return err
	}
	resolved, err := filepath.EvalSymlinks(containerPoint)
	if err != nil {
		return err
	}
	if filepath.Clean(resolved) != filepath.Clean(containerPoint) {
		return errors.New("mount point contains a symlink")
	}
	info, err := os.Stat(containerPoint)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("mount point is not a directory")
	}
	return nil
}

// scanMount uses only fixed ClamAV options, an end-of-options delimiter, and
// a validated absolute mount path. It never invokes a shell or destructive
// ClamAV flags. The caller's context cancels on unmount or shutdown.
func scanMount(ctx context.Context, mount mountinfo.Record, hostPrefix string, timeout time.Duration) scanResult {
	result := scanResult{mount: mount}
	if err := ctx.Err(); err != nil {
		result.status = scanCancelled
		result.err = err
		return result
	}
	if err := liveMount(mount, hostPrefix); err != nil {
		result.status = scanIncomplete
		if errors.Is(err, errMountDisappeared) {
			result.status = scanCancelled
		}
		result.err = err
		return result
	}
	containerPoint, err := hostPathInContainer(hostPrefix, mount.Point)
	if err != nil {
		result.status = scanIncomplete
		result.err = err
		return result
	}
	if timeout <= 0 {
		result.status = scanIncomplete
		result.err = errors.New("scan timeout must be positive")
		return result
	}
	commandCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// ClamAV checks access(R_OK) before opening each file and does not honor
	// CAP_DAC_READ_SEARCH for a non-root UID, so only clamscan runs as root.
	command := exec.CommandContext(commandCtx, sudoBinary, "-n", clamscanBinary,
		"--recursive=yes", "--cross-fs=no", "--follow-dir-symlinks=0", "--follow-file-symlinks=0",
		"--suppress-ok-results", "--", containerPoint)
	command.Env = []string{"PATH=/usr/bin:/bin", "LANG=C"}
	var output boundedOutput
	command.Stdout = &output
	command.Stderr = &output
	err = command.Run()
	result.evidence = hostScanOutput(strings.TrimSpace(string(output.data)), hostPrefix)
	if ctx.Err() != nil {
		result.status = scanCancelled
		result.err = ctx.Err()
		return result
	}
	if commandCtx.Err() != nil {
		result.status = scanIncomplete
		result.err = commandCtx.Err()
		return result
	}
	if output.truncated {
		result.status = scanIncomplete
		result.err = errors.New("scanner output exceeded limit")
		return result
	}
	if identityErr := liveMount(mount, hostPrefix); identityErr != nil {
		result.status = scanIncomplete
		if errors.Is(identityErr, errMountDisappeared) {
			result.status = scanCancelled
		}
		result.err = identityErr
		return result
	}
	if err == nil {
		result.status = scanClean
		return result
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		result.status = scanInfected
		return result
	}
	result.status = scanIncomplete
	result.err = fmt.Errorf("clamscan: %w", err)
	return result
}
