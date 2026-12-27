package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const mountInfoFixture = "42 1 8:1 / / rw - ext4 /dev/sda1 rw\n43 42 8:2 / /media/My\\040Drive rw - vfat /dev/sdb1 rw\n"

// Requirements: security-monitoring/FR-002.
func TestParseMountInfoDecodesPath(t *testing.T) {
	t.Parallel()
	mounts, err := parseMountInfo(strings.NewReader(mountInfoFixture))
	if err != nil {
		t.Fatalf("parse mountinfo: %v", err)
	}
	if mounts[43].Point != "/media/My Drive" {
		t.Fatalf("point = %q", mounts[43].Point)
	}
}

// Requirements: security-monitoring/FR-002.
func TestParseMountInfoRejectsMalformedSnapshot(t *testing.T) {
	t.Parallel()
	_, err := parseMountInfo(strings.NewReader(mountInfoFixture + "bad record\n"))
	if err == nil {
		t.Fatal("malformed snapshot accepted")
	}
}

// Requirements: security-monitoring/FR-002.
func TestChangedMountsEmitsUnmount(t *testing.T) {
	t.Parallel()
	before, err := parseMountInfo(strings.NewReader(mountInfoFixture))
	if err != nil {
		t.Fatalf("parse before: %v", err)
	}
	after, err := parseMountInfo(strings.NewReader(strings.Split(mountInfoFixture, "\n")[0] + "\n"))
	if err != nil {
		t.Fatalf("parse after: %v", err)
	}
	changes := changedMounts(before, after, nil)
	if len(changes) != 1 || changes[0].action != "unmounted" {
		t.Fatalf("changes = %v", changes)
	}
}

// Requirements: security-monitoring/FR-002.
// TestChangedMountsIgnoresUserRuntimeMounts verifies session mounts produce no lifecycle events.
func TestChangedMountsIgnoresUserRuntimeMounts(t *testing.T) {
	t.Parallel()
	for _, point := range []string{"/run/user", "/run/user/1001", "/run/user/1001/gvfs"} {
		t.Run(point, func(t *testing.T) {
			before := map[uint64]mountRecord{}
			after := map[uint64]mountRecord{42: {ID: 42, Point: point}}
			if got := changedMounts(before, after, []string{"/run/user"}); len(got) != 0 {
				t.Fatalf("changes for %q = %v", point, got)
			}
		})
	}
}

// Requirements: security-monitoring/FR-002.
// TestChangedMountsIgnoresPortScanNamespace verifies the test helper's nsfs mount is silent.
func TestChangedMountsIgnoresPortScanNamespace(t *testing.T) {
	t.Parallel()
	namespace := mountRecord{ID: 42, Point: "/run/netns/litenas-scan-test", FSType: "nsfs"}
	for name, snapshots := range map[string][2]map[uint64]mountRecord{
		"mounted":   {{}, {42: namespace}},
		"unmounted": {{42: namespace}, {}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := changedMounts(snapshots[0], snapshots[1], []string{"/run/netns/litenas-scan-test"}); len(got) != 0 {
				t.Fatalf("changes = %v", got)
			}
		})
	}
}

// Requirements: security-monitoring/FR-002.
// TestChangedMountsReportsOtherNamespaceMounts keeps unrelated nsfs events observable.
func TestChangedMountsReportsOtherNamespaceMounts(t *testing.T) {
	t.Parallel()
	after := map[uint64]mountRecord{42: {ID: 42, Point: "/run/netns/other", FSType: "nsfs"}}
	if got := changedMounts(map[uint64]mountRecord{}, after, nil); len(got) != 1 {
		t.Fatalf("changes = %v", got)
	}
}

// Requirements: security-monitoring/FR-002.
// TestChangedMountsUsesConfiguredPrefixes verifies Docker mounts stay out of
// lifecycle publication when their paths are excluded.
func TestChangedMountsUsesConfiguredPrefixes(t *testing.T) {
	t.Parallel()
	prefixes := []string{"/run/user", "/run/docker/netns", "/var/lib/docker/zfs/graph"}
	for _, point := range []string{
		"/var/lib/docker/zfs/graph/2aff85a0",
		"/run/docker/netns/cb48e21a3083",
	} {
		t.Run(point, func(t *testing.T) {
			mount := mountRecord{ID: 42, Point: point, FSType: "zfs"}
			for action, snapshots := range map[string][2]map[uint64]mountRecord{
				"mounted":   {{}, {42: mount}},
				"unmounted": {{42: mount}, {}},
			} {
				t.Run(action, func(t *testing.T) {
					if got := changedMounts(snapshots[0], snapshots[1], prefixes); len(got) != 0 {
						t.Fatalf("changes for %q = %v", point, got)
					}
				})
			}
		})
	}
}

// Requirements: security-monitoring/FR-002.
func TestChangedMountsIncludesOtherDirectory(t *testing.T) {
	t.Parallel()
	after := map[uint64]mountRecord{42: {ID: 42, Point: "/mnt/storage", FSType: "ext4"}}
	if got := changedMounts(map[uint64]mountRecord{}, after, []string{"/run/docker/netns"}); len(got) != 1 {
		t.Fatalf("changes = %v", got)
	}
}

// Requirements: security-monitoring/FR-002.
func TestDiffMountsUsesFirstSnapshotAsBaseline(t *testing.T) {
	t.Parallel()
	mounts, err := parseMountInfo(strings.NewReader(mountInfoFixture))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	snapshots := make(chan mountSnapshot, 1)
	intents := make(chan mountIntent, 1)
	snapshots <- mountSnapshot{mounts: mounts, at: time.Now()}
	close(snapshots)
	diffMounts(snapshots, intents, nil, nil)
	if len(intents) != 0 {
		t.Fatalf("startup intents = %d", len(intents))
	}
}

// TestMountTableReaderSkipsUnchangedReads checks that only validated changes
// are forwarded and that malformed data never replaces the last good read.
// Requirements: security-monitoring/FR-002.
func TestMountTableReaderSkipsUnchangedReads(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "mountinfo")
	reader := mountTableReader{path: path}
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write(mountInfoFixture)
	if mounts, err := reader.read(); err != nil || len(mounts) != 2 {
		t.Fatalf("initial read = %v, %v, want two mounts", mounts, err)
	}
	if mounts, err := reader.read(); err != nil || mounts != nil {
		t.Fatalf("unchanged read = %v, %v, want nil", mounts, err)
	}

	write("invalid mount record")
	for range 2 {
		if _, err := reader.read(); err == nil {
			t.Fatal("invalid data was accepted or treated as unchanged")
		}
	}
	write(mountInfoFixture)
	if mounts, err := reader.read(); err != nil || mounts != nil {
		t.Fatalf("restored read = %v, %v, want last valid snapshot", mounts, err)
	}

	write(strings.Replace(mountInfoFixture, "/dev/sdb1", "/dev/sdc1", 1))
	mounts, err := reader.read()
	if err != nil || mounts[43].Source != "/dev/sdc1" {
		t.Fatalf("changed read = %v, %v, want updated source", mounts, err)
	}
}
