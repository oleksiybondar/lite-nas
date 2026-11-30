package backgroundtasks

import (
	"bytes"
	"io"
	"sync"
)

const suppressedSudoAuditWarning = "sudo: unable to send audit message: Operation not permitted"

var suppressedOutputLines = [...]string{
	suppressedSudoAuditWarning,
}

// filteredOutputWriter removes only configured complete noise lines from command output.
type filteredOutputWriter struct {
	mu          sync.Mutex
	destination io.Writer
	pending     []byte
}

// newFilteredOutputWriter creates a streaming filter in front of bounded task capture.
func newFilteredOutputWriter(destination io.Writer) *filteredOutputWriter {
	return &filteredOutputWriter{destination: destination}
}

// Write forwards output incrementally while holding only prefixes that may match a filtered line.
func (writer *filteredOutputWriter) Write(data []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	for offset := 0; offset < len(data); {
		newline := bytes.IndexByte(data[offset:], '\n')
		if newline < 0 {
			writer.pending = append(writer.pending, data[offset:]...)
			if !couldMatchSuppressedOutputLine(writer.pending) {
				if _, err := writer.destination.Write(writer.pending); err != nil {
					return len(data), err
				}
				writer.pending = writer.pending[:0]
			}
			return len(data), nil
		}
		end := offset + newline + 1
		writer.pending = append(writer.pending, data[offset:end]...)
		if !isSuppressedOutputLine(writer.pending) {
			if _, err := writer.destination.Write(writer.pending); err != nil {
				return end, err
			}
		}
		writer.pending = writer.pending[:0]
		offset = end
	}
	return len(data), nil
}

// Flush forwards a final unterminated line unless it exactly matches configured noise.
func (writer *filteredOutputWriter) Flush() error {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	if len(writer.pending) == 0 {
		return nil
	}
	if !isSuppressedOutputLine(writer.pending) {
		if _, err := writer.destination.Write(writer.pending); err != nil {
			return err
		}
	}
	writer.pending = writer.pending[:0]
	return nil
}

// couldMatchSuppressedOutputLine bounds buffering to prefixes of configured noise lines.
func couldMatchSuppressedOutputLine(value []byte) bool {
	for _, line := range suppressedOutputLines {
		if len(value) <= len(line) && bytes.Equal(value, []byte(line[:len(value)])) {
			return true
		}
		if len(value) == len(line)+1 && value[len(line)] == '\r' && bytes.Equal(value[:len(line)], []byte(line)) {
			return true
		}
	}
	return false
}

// isSuppressedOutputLine checks exact line content, accepting LF or CRLF endings.
func isSuppressedOutputLine(value []byte) bool {
	if len(value) > 0 && value[len(value)-1] == '\n' {
		value = value[:len(value)-1]
	}
	if len(value) > 0 && value[len(value)-1] == '\r' {
		value = value[:len(value)-1]
	}
	for _, line := range suppressedOutputLines {
		if bytes.Equal(value, []byte(line)) {
			return true
		}
	}
	return false
}

var _ io.Writer = (*filteredOutputWriter)(nil)
