package parser

import (
	"errors"
	"strconv"
	"strings"

	"lite-nas/shared/metrics"
)

// CPUStatParser parses aggregate and per-core counters from Linux /proc/stat.
type CPUStatParser struct{}

// Parse walks the CPU records in kernel order and requires an aggregate record.
func (CPUStatParser) Parse(data string) (metrics.CPURawSample, error) {
	var sample metrics.CPURawSample
	var hasTotal bool
	for line := range strings.SplitSeq(data, "\n") {
		if !strings.HasPrefix(line, "cpu") {
			continue
		}

		name, cpu, err := parseCPUStatLine(line)
		if err != nil {
			return metrics.CPURawSample{}, err
		}
		if name == "cpu" {
			sample.Total = cpu
			hasTotal = true
		} else {
			sample.Cores = append(sample.Cores, cpu)
		}
	}
	if !hasTotal {
		return metrics.CPURawSample{}, errors.New("missing aggregated cpu line")
	}
	return sample, nil
}

// parseCPUStatLine sums the counters directly and tracks idle plus I/O wait.
func parseCPUStatLine(line string) (string, metrics.CPUCoreRawSample, error) {
	var name string
	var sample metrics.CPUCoreRawSample
	fieldIndex := 0
	for field := range strings.FieldsSeq(line) {
		if fieldIndex == 0 {
			name = field
		} else {
			counter, err := strconv.ParseUint(field, 10, 64)
			if err != nil {
				return "", metrics.CPUCoreRawSample{}, err
			}
			sample.Total += counter
			// The first field is the CPU label. Idle and iowait follow user, nice and system.
			if fieldIndex == 4 || fieldIndex == 5 {
				sample.Idle += counter
			}
		}
		fieldIndex++
	}
	if fieldIndex < 5 {
		return "", metrics.CPUCoreRawSample{}, errors.New("cpu line has too few fields")
	}
	return name, sample, nil
}
