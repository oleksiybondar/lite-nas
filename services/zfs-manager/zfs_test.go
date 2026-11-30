package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	contract "lite-nas/shared/contracts/zfsmanager"
)

// Requirements: zfs-manager/SR-002.
// TestValidNameRejectsMalformedOperands checks names before they reach a host command.
func TestValidNameRejectsMalformedOperands(t *testing.T) {
	for _, name := range []string{"-o", "tank/../../root", "tank//home", "tank/home@-bad", "-r@daily", "tank@-bad", "tank@daily@weekly"} {
		t.Run(name, func(t *testing.T) {
			if validName("snapshot", name) {
				t.Fatalf("accepted %q", name)
			}
		})
	}
}

// TestValidSnapshotName accepts snapshots of root and nested datasets.
func TestValidSnapshotName(t *testing.T) {
	for _, name := range []string{"tank@daily", "tank/home@daily"} {
		t.Run(name, func(t *testing.T) {
			if !validName("snapshot", name) {
				t.Fatalf("snapshot %q rejected", name)
			}
		})
	}
}

// TestCreateRejectsInsufficientMirrorDevices checks topology before command execution.
func TestCreateRejectsInsufficientMirrorDevices(t *testing.T) {
	err := (zfsRunner{}).create(context.Background(), contract.CreateRequest{Kind: "pool", Name: "tank", Layout: "mirror", Devices: []string{"/dev/sda"}})
	if err == nil {
		t.Fatal("mirror with one device accepted")
	}
}

// TestCreateRejectsOptionShapedName checks the ZFS operand boundary.
func TestCreateRejectsOptionShapedName(t *testing.T) {
	err := (zfsRunner{}).create(context.Background(), contract.CreateRequest{Kind: "dataset", Name: "-o"})
	if err == nil {
		t.Fatal("option-shaped name accepted")
	}
}

// TestSetRejectsUnsupportedProperty prevents arbitrary ZFS property arguments.
func TestSetRejectsUnsupportedProperty(t *testing.T) {
	err := (zfsRunner{}).set(context.Background(), contract.SetRequest{Kind: "dataset", Name: "tank/home", Property: "keylocation", Value: "file:///tmp/key"})
	if err == nil {
		t.Fatal("unsupported property accepted")
	}
}

// Requirements: zfs-manager/SR-002.
// TestSetRejectsHostSystemMountpoint keeps editable mounts under /mnt.
func TestSetRejectsHostSystemMountpoint(t *testing.T) {
	err := (zfsRunner{}).set(context.Background(), contract.SetRequest{Kind: "dataset", Name: "tank/home", Property: "mountpoint", Value: "/etc"})
	if err == nil {
		t.Fatal("system mountpoint accepted")
	}
}

// TestDevicePathRejectsNonBlockFile ensures pool devices are actual block nodes.
func TestDevicePathRejectsNonBlockFile(t *testing.T) {
	if _, err := devicePath("/dev/null"); err == nil {
		t.Fatal("character device accepted")
	}
}

// TestNewZFSObjectItemSerializesEmptyDevices keeps non-pool inventory JSON arrays non-null.
func TestNewZFSObjectItemSerializesEmptyDevices(t *testing.T) {
	item := newZFSObjectItem(map[string]string{"name": "tank/home"}, "dataset")
	encoded, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"devices":[]`) {
		t.Fatalf("expected an empty devices array, got %s", encoded)
	}
}

// mustAddObjectProperties applies fixture output that must be valid.
func mustAddObjectProperties(t *testing.T, items []contract.Item, positions map[string]int, output string) {
	t.Helper()
	if err := addObjectProperties(items, positions, output); err != nil {
		t.Fatal(err)
	}
}

// TestAddObjectPropertiesIncludesRootDataset keeps properties for the pool's root filesystem.
func TestAddObjectPropertiesIncludesRootDataset(t *testing.T) {
	items := []contract.Item{{Name: "tank", Kind: "dataset", Properties: map[string]string{}}}
	mustAddObjectProperties(t, items, map[string]int{"dataset:tank": 0}, "tank\tcompression\tlz4\tlocal\n")
	if items[0].Properties["compression"] != "lz4" {
		t.Fatalf("root dataset property missing: %v", items[0].Properties)
	}
}

// TestAddPoolDevicesReadsConfigRows keeps only the device paths for the selected pool.
func TestAddPoolDevicesReadsConfigRows(t *testing.T) {
	items := []contract.Item{{Name: "tank", Kind: "pool"}}
	addPoolDevices(items, map[string]int{"pool:tank": 0}, "  pool: tank\nconfig:\n\n NAME STATE READ WRITE CKSUM\n tank ONLINE 0 0 0\n   mirror-0 ONLINE 0 0 0\n     /dev/sda1 ONLINE 0 0 0\n     /dev/sdb1 ONLINE 0 0 0\nerrors: No known data errors\n")
	if len(items[0].Devices) != 2 {
		t.Fatalf("expected both pool devices, got %v", items[0].Devices)
	}
}
