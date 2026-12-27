package workers

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"

	"lite-nas/shared/metrics"
)

// parseDiskStatsFile reads one diskstats file and parses it into device I/O
// counters keyed by runtime node name.
func parseDiskStatsFile(path string) (map[string]metrics.DiskDeviceIOCounters, error) {
	content, err := readTrustedFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	return parseDiskStats(string(content))
}

// parseDiskStats parses Linux /proc/diskstats content into device I/O counters
// keyed by runtime node name.
func parseDiskStats(content string) (map[string]metrics.DiskDeviceIOCounters, error) {
	result := make(map[string]metrics.DiskDeviceIOCounters)
	scanner := bufio.NewScanner(strings.NewReader(content))

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		node, counters, err := parseDiskStatsLine(line)
		if err != nil {
			return nil, err
		}

		result[node] = counters
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan diskstats: %w", err)
	}

	return result, nil
}

// parseDiskStatsLine parses one /proc/diskstats line.
func parseDiskStatsLine(line string) (string, metrics.DiskDeviceIOCounters, error) {
	// Keep the counters we publish on the stack. Validate any newer fields
	// as well, so malformed rows still fail instead of returning partial data.
	var values [17]uint64
	var node string
	fieldCount := 0
	for field := range strings.FieldsSeq(line) {
		switch {
		case fieldCount == 2:
			node = field
		case fieldCount >= 3:
			value, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				return "", metrics.DiskDeviceIOCounters{}, fmt.Errorf("parse uint %q: %w", field, err)
			}
			if index := fieldCount - 3; index < len(values) {
				values[index] = value
			}
		}
		fieldCount++
	}
	if fieldCount < 14 {
		return "", metrics.DiskDeviceIOCounters{}, fmt.Errorf("diskstats line has %d fields, want at least 14", fieldCount)
	}

	counters := metrics.DiskDeviceIOCounters{
		ReadsCompleted:   values[0],
		ReadsMerged:      values[1],
		SectorsRead:      values[2],
		ReadTimeMS:       values[3],
		WritesCompleted:  values[4],
		WritesMerged:     values[5],
		SectorsWritten:   values[6],
		WriteTimeMS:      values[7],
		IOInProgress:     values[8],
		IOTimeMS:         values[9],
		WeightedIOTimeMS: values[10],
	}

	if fieldCount >= 18 {
		counters.DiscardsCompleted = uint64Pointer(values[11])
		counters.DiscardsMerged = uint64Pointer(values[12])
		counters.SectorsDiscarded = uint64Pointer(values[13])
		counters.DiscardTimeMS = uint64Pointer(values[14])
	}
	if fieldCount >= 20 {
		counters.FlushesCompleted = uint64Pointer(values[15])
		counters.FlushTimeMS = uint64Pointer(values[16])
	}

	return node, counters, nil
}
