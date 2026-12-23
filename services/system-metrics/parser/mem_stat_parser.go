package parser

import (
	"errors"
	"strconv"
	"strings"

	"lite-nas/shared/metrics"
)

// MemStatParser parses RAM and swap usage from Linux /proc/meminfo.
type MemStatParser struct{}

// Parse returns RAM and swap samples from one read of /proc/meminfo.
// RAM requires MemTotal and MemAvailable. Swap is available when both
// SwapTotal and SwapFree are present, including when both counters are zero.
func (MemStatParser) Parse(data string) (metrics.MemSample, *metrics.MemSample, error) {
	values := make(map[string]uint64, 4)
	for line := range strings.SplitSeq(data, "\n") {
		key, _, _ := strings.Cut(line, ":")
		switch key {
		case "MemTotal", "MemAvailable", "SwapTotal", "SwapFree":
			valueKB, err := parseMemStatLine(line)
			if err != nil {
				return metrics.MemSample{}, nil, err
			}
			values[key] = valueKB
		}
	}

	totalKB, hasTotal := values["MemTotal"]
	availableKB, hasAvailable := values["MemAvailable"]
	if !hasTotal || !hasAvailable {
		return metrics.MemSample{}, nil, errors.New("missing required meminfo lines")
	}

	mem := buildMemSample(totalKB, availableKB)
	swapTotalKB, hasSwapTotal := values["SwapTotal"]
	swapFreeKB, hasSwapFree := values["SwapFree"]
	if !hasSwapTotal || !hasSwapFree {
		return mem, nil, nil
	}

	swap := buildMemSample(swapTotalKB, swapFreeKB)
	return mem, &swap, nil
}

// parseMemStatLine reads a capacity in kB from a recognized meminfo line.
func parseMemStatLine(line string) (uint64, error) {
	var hasLabel bool
	for field := range strings.FieldsSeq(line) {
		if hasLabel {
			// Reserve ten bits for conversion from kB to bytes.
			return strconv.ParseUint(field, 10, 64-10)
		}
		hasLabel = true
	}
	return 0, errors.New("meminfo line has too few fields")
}

// buildMemSample converts memory values in kB into the final memory sample.
func buildMemSample(totalKB uint64, availableKB uint64) metrics.MemSample {
	totalBytes := totalKB * 1024
	availableBytes := availableKB * 1024
	usedBytes := totalBytes - min(totalBytes, availableBytes)

	var usedPct float64
	if totalBytes > 0 {
		usedPct = float64(usedBytes) / float64(totalBytes) * 100
	}

	return metrics.MemSample{
		TotalBytes: totalBytes,
		UsedBytes:  usedBytes,
		UsedPct:    usedPct,
	}
}
