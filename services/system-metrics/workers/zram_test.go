package workers

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"lite-nas/shared/metrics"
)

// TestReadZramSample verifies that only active zram swap contributes to the sample.
func TestReadZramSample(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	files := map[string]string{
		"proc/swaps": "Filename Type Size Used Priority\n/dev/sda1 partition 512 512 -2\n/dev/zram0 partition 256 128 100\n/dev/zram1 partition 768 128 100\n",
		"sys/devices/virtual/block/zram0/mm_stat": "131072 65536 73728 0 0 0 0 0 0\n",
		"sys/devices/virtual/block/zram1/mm_stat": "131072 65536 81920 0 0 0 0 0 0\n",
	}
	for name, content := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ramUsed := uint64(73728 + 81920)
	want := &metrics.ZramSample{
		MemSample:    metrics.MemSample{TotalBytes: 1024 * 1024, UsedBytes: 256 * 1024, UsedPct: 25},
		RamUsedBytes: &ramUsed,
	}
	if got := readZramSample(root); !reflect.DeepEqual(got, want) {
		t.Fatalf("readZramSample() = %#v, want %#v", got, want)
	}

	if err := os.Remove(filepath.Join(root, "sys/devices/virtual/block/zram1/mm_stat")); err != nil {
		t.Fatal(err)
	}
	want.RamUsedBytes = nil
	if got := readZramSample(root); !reflect.DeepEqual(got, want) {
		t.Fatalf("readZramSample() without all mm_stat files = %#v, want %#v", got, want)
	}

	swaps := filepath.Join(root, "proc/swaps")
	if err := os.WriteFile(swaps, []byte("Filename Type Size Used Priority\n/dev/sda1 partition 512 512 -2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readZramSample(root); got != nil {
		t.Fatalf("readZramSample() with only disk swap = %#v, want nil", got)
	}
}
