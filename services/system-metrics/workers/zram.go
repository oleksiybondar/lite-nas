package workers

import (
	"os"
	"strconv"
	"strings"

	"lite-nas/shared/config"
	"lite-nas/shared/metrics"
)

// readZramSample sums the active zram entries from procfs and reads their physical allocation from sysfs.
// Missing swap data does not interrupt CPU, RAM, or aggregate swap collection.
func readZramSample(hostPrefix string) *metrics.ZramSample {
	if hostPrefix == "" {
		return nil
	}
	data, err := os.ReadFile(config.HostPath(hostPrefix, "/proc/swaps"))
	if err != nil {
		return nil
	}

	var sample metrics.ZramSample
	var ramUsed uint64
	hasRAMStats := true
	for line := range strings.SplitSeq(string(data), "\n") {
		var fields [5]string
		n := 0
		for field := range strings.FieldsSeq(line) {
			n++
			if n > len(fields) {
				break
			}
			fields[n-1] = field
		}
		if n != len(fields) {
			continue
		}
		index, isZram := strings.CutPrefix(fields[0], "/dev/zram")
		if _, err := strconv.ParseUint(index, 10, 32); !isZram || err != nil {
			continue
		}
		totalKiB, totalErr := strconv.ParseUint(fields[2], 10, 54)
		usedKiB, usedErr := strconv.ParseUint(fields[3], 10, 54)
		if totalErr != nil || usedErr != nil || usedKiB > totalKiB {
			return nil
		}
		sample.TotalBytes += totalKiB * 1024
		sample.UsedBytes += usedKiB * 1024
		allocated, err := readZramAllocatedRAM(hostPrefix, "zram"+index)
		hasRAMStats = hasRAMStats && err == nil
		ramUsed += allocated
	}
	if sample.TotalBytes == 0 {
		return nil
	}
	sample.UsedPct = 100 * float64(sample.UsedBytes) / float64(sample.TotalBytes)
	if hasRAMStats {
		sample.RamUsedBytes = &ramUsed
	}
	return &sample
}

// readZramAllocatedRAM returns mem_used_total, the third field of the kernel's mm_stat record.
func readZramAllocatedRAM(hostPrefix, device string) (uint64, error) {
	data, err := os.ReadFile(config.HostPath(hostPrefix, "/sys/devices/virtual/block/"+device+"/mm_stat"))
	if err != nil {
		return 0, err
	}
	index := 0
	for field := range strings.FieldsSeq(string(data)) {
		if index == 2 {
			return strconv.ParseUint(field, 10, 64)
		}
		index++
	}
	return 0, strconv.ErrSyntax
}
