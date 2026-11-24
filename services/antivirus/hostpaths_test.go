package main

import (
	"testing"

	"lite-nas/shared/mountinfo"
)

func TestHostPathInContainerMapsHostPath(t *testing.T) {
	t.Parallel()

	got, err := hostPathInContainer("/mnt/host", "/media/usb")
	if err != nil {
		t.Fatalf("hostPathInContainer() error = %v", err)
	}
	if got != "/mnt/host/media/usb" {
		t.Fatalf("hostPathInContainer() = %q, want /mnt/host/media/usb", got)
	}
}

func TestHostPathInContainerAcceptsNativeRoot(t *testing.T) {
	t.Parallel()

	got, err := hostPathInContainer("/", "/media/usb")
	if err != nil {
		t.Fatalf("hostPathInContainer() error = %v", err)
	}
	if got != "/media/usb" {
		t.Fatalf("hostPathInContainer() = %q, want /media/usb", got)
	}
}

func TestHostPathInContainerRejectsUncleanHostPath(t *testing.T) {
	t.Parallel()

	if _, err := hostPathInContainer("/mnt/host", "/media/../etc"); err == nil {
		t.Fatal("hostPathInContainer() accepted a parent traversal")
	}
}

func TestHostScanOutputRestoresHostPaths(t *testing.T) {
	t.Parallel()

	got := hostScanOutput("FOUND /mnt/host/mnt/usb/eicar.com", "/mnt/host")
	if got != "FOUND /mnt/usb/eicar.com" {
		t.Fatalf("hostScanOutput() = %q, want host path", got)
	}
}

func TestHostMountPointMapsNestedMount(t *testing.T) {
	t.Parallel()

	got, ok := hostMountPoint("/mnt/host", "/mnt/host/mnt/usb")
	if !ok || got != "/mnt/usb" {
		t.Fatalf("hostMountPoint() = (%q, %t), want (/mnt/usb, true)", got, ok)
	}
}

func TestHostMountPointRejectsPrefixSibling(t *testing.T) {
	t.Parallel()

	if _, ok := hostMountPoint("/mnt/host", "/mnt/hosted/mnt/usb"); ok {
		t.Fatal("hostMountPoint() accepted a path outside the host root")
	}
}

func TestHostMountsTranslatesHostRootAndSubmount(t *testing.T) {
	t.Parallel()

	mounts := map[uint64]mountinfo.Record{
		10: {ID: 10, Point: "/mnt/host", Source: "/dev/sda1", FSType: "ext4"},
		20: {ID: 20, Point: "/mnt/host/mnt/usb", Source: "/dev/sdb1", FSType: "exfat"},
		30: {ID: 30, Point: "/tmp", Source: "tmpfs", FSType: "tmpfs"},
	}
	got, err := hostMounts(mounts, "/mnt/host")
	if err != nil {
		t.Fatalf("hostMounts() error = %v", err)
	}
	if got[20] != (mountinfo.Record{ID: 20, Point: "/mnt/usb", Source: "/dev/sdb1", FSType: "exfat"}) {
		t.Fatalf("translated submount = %+v", got[20])
	}
}

func TestHostMountsRejectsMissingHostRoot(t *testing.T) {
	t.Parallel()

	if _, err := hostMounts(map[uint64]mountinfo.Record{
		10: {ID: 10, Point: "/", Source: "overlay", FSType: "overlay"},
	}, "/mnt/host"); err == nil {
		t.Fatal("hostMounts() accepted a missing host root bind mount")
	}
}
