package workers

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// iostatSampler owns the continuous zpool command and keeps the newest complete report.
type iostatSampler struct {
	stream *iostatStream
}

// iostatStream tracks one command until its reader and process have both exited.
type iostatStream struct {
	cancel  context.CancelFunc
	ctx     context.Context
	reports chan string
	done    chan struct{}
	err     error // Read only after done is closed.
}

// next waits for a complete report and restarts a terminated command on a later tick.
func (s *iostatSampler) next(ctx context.Context, path string) (string, error) {
	if s.stream != nil {
		select {
		case <-s.stream.done:
			s.stop()
			s.stream = nil
		default:
			if s.stream.ctx.Err() != nil {
				return "", fmt.Errorf("zpool iostat stream is still stopping")
			}
		}
	}
	if s.stream == nil {
		stream, err := startIostatStream(ctx, path)
		if err != nil {
			return "", err
		}
		s.stream = stream
	}
	stream := s.stream
	timer := time.NewTimer(zpoolCommandTimeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-stream.done:
		s.stop()
		s.stream = nil
		return "", stream.err
	case <-timer.C:
		s.stop()
		return "", fmt.Errorf("zpool iostat report timed out after %s", zpoolCommandTimeout)
	case report := <-stream.reports:
		return report, nil
	}
}

// stop cancels the command. The reader goroutine reaps it before it can be replaced.
func (s *iostatSampler) stop() {
	if s.stream != nil {
		s.stream.cancel()
	}
}

// startIostatStream starts the allowlisted sampler and reads reports until it exits.
func startIostatStream(ctx context.Context, path string) (*iostatStream, error) {
	resolvedPath, err := validateZpoolPath(path)
	if err != nil {
		return nil, err
	}
	commandCtx, cancel := context.WithCancel(ctx)
	// #nosec G204 -- executable path is strictly allowlisted and arguments are fixed.
	command := exec.CommandContext(commandCtx, resolvedPath, zpoolIostatArgs...)
	stdout, err := command.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	if err := command.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("start zpool iostat: %w", err)
	}

	stream := &iostatStream{ctx: commandCtx, cancel: cancel, reports: make(chan string, 1), done: make(chan struct{})}
	go func() {
		defer close(stream.done)
		defer cancel()
		readErr := readIostatReports(stdout, stream.publishReport)
		if readErr != nil {
			cancel()
		}
		waitErr := command.Wait()
		switch {
		case readErr != nil:
			stream.err = fmt.Errorf("read zpool iostat stream: %w", readErr)
		case waitErr != nil:
			stream.err = fmt.Errorf("zpool iostat stream failed: %w", waitErr)
		default:
			stream.err = fmt.Errorf("zpool iostat stream ended")
		}
	}()
	return stream, nil
}

// readIostatReports groups scripted rows by the timestamp printed before each
// sample. The next timestamp confirms that every pool row has arrived.
func readIostatReports(reader io.Reader, publish func(string)) error {
	const maxReportBytes = 1024 * 1024
	scanner := bufio.NewScanner(reader)
	var report strings.Builder
	var haveTimestamp bool
	for scanner.Scan() {
		line := scanner.Text()
		if _, err := strconv.ParseUint(line, 10, 64); err == nil {
			if report.Len() > 0 {
				publish(report.String())
				report.Reset()
			}
			haveTimestamp = true
			continue
		}
		if line == "" {
			continue
		}
		if !haveTimestamp {
			return fmt.Errorf("expected a zpool iostat report timestamp")
		}
		if report.Len()+len(line)+1 > maxReportBytes {
			return fmt.Errorf("zpool iostat report exceeds %d bytes", maxReportBytes)
		}
		report.WriteString(line)
		report.WriteByte('\n')
	}
	return scanner.Err()
}

// publishReport keeps the newest report when the polling consumer is busy.
func (s *iostatStream) publishReport(report string) {
	select {
	case <-s.reports:
	default:
	}
	s.reports <- report
}
