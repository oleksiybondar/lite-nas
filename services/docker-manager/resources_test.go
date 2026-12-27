package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	contract "lite-nas/shared/contracts/dockermanager"
)

// TestCollectContainerUsage verifies active cgroup counters and missing swap accounting.
// Requirements: docker-manager/FR-009.
func TestCollectContainerUsage(t *testing.T) {
	id := strings.Repeat("a", 64)
	root := t.TempDir()
	path := filepath.Join(root, "system.slice", "docker-"+id+".scope")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"memory.current": "4096\n",
		"memory.stat":    "inactive_file 1024\n",
		"cpu.stat":       "usage_usec 1234\nuser_usec 1000\n",
	} {
		if err := os.WriteFile(filepath.Join(path, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	items := []contract.Container{{ID: id, State: "running"}}
	collectContainerUsage(t.Context(), root, items)
	usage := items[0].Usage
	if usage == nil || usage.RAMBytes == nil || *usage.RAMBytes != 3072 ||
		usage.CPUPercent == nil || *usage.CPUPercent != 0 || usage.SwapBytes != nil {
		t.Fatalf("unexpected usage: %+v", usage)
	}
}
