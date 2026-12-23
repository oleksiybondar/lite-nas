package workers

import (
	"slices"
	"strings"
	"testing"
)

// TestReadIostatReportsKeepsCompleteSamples verifies startup's empty timestamp,
// multiple pools in one report, and closure before the last report is complete.
// Requirements: zfs-metrics-svc/FR-002.
func TestReadIostatReportsKeepsCompleteSamples(t *testing.T) {
	const first = "tank\t300\t700\t1\t2\t3\t4\nbackup\t100\t900\t10\t20\t30\t40\n"
	const second = "tank\t300\t700\t5\t6\t7\t8\n"
	input := "100\n101\n" + first + "102\n" + second + "103\nbackup\t100"
	var reports []string
	err := readIostatReports(strings.NewReader(input), func(report string) {
		reports = append(reports, report)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(reports, []string{first, second}) {
		t.Fatalf("reports = %q, want two complete reports in order", reports)
	}
}

// TestIostatStreamKeepsLatestReport verifies that a slow poll does not build
// a backlog of obsolete I/O samples.
// Requirements: zfs-metrics-svc/FR-002.
func TestIostatStreamKeepsLatestReport(t *testing.T) {
	stream := iostatStream{reports: make(chan string, 1)}
	stream.publishReport("older")
	stream.publishReport("latest")
	if report := <-stream.reports; report != "latest" {
		t.Fatalf("report = %q, want latest", report)
	}
}
