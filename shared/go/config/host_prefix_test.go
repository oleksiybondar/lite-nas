package config_test

import (
	"testing"

	"lite-nas/shared/config"

	"gopkg.in/ini.v1"
)

func TestHostPrefixUsesSharedDefault(t *testing.T) {
	t.Parallel()

	got, err := config.HostPrefix(ini.Empty().Section("scan"))
	if err != nil {
		t.Fatalf("HostPrefix() error = %v", err)
	}
	if got != config.DefaultHostPrefix {
		t.Fatalf("HostPrefix() = %q, want %q", got, config.DefaultHostPrefix)
	}
}

func TestHostPrefixAcceptsNativeRoot(t *testing.T) {
	t.Parallel()

	section := ini.Empty().Section("scan")
	section.Key("host_prefix").SetValue("/")
	got, err := config.HostPrefix(section)
	if err != nil {
		t.Fatalf("HostPrefix() error = %v", err)
	}
	if got != "/" {
		t.Fatalf("HostPrefix() = %q, want /", got)
	}
}

func TestHostPrefixRejectsRelativePath(t *testing.T) {
	t.Parallel()

	section := ini.Empty().Section("scan")
	section.Key("host_prefix").SetValue("mnt/host")
	if _, err := config.HostPrefix(section); err == nil {
		t.Fatal("HostPrefix() accepted a relative path")
	}
}

func TestHostPrefixRejectsUncleanPath(t *testing.T) {
	t.Parallel()

	section := ini.Empty().Section("scan")
	section.Key("host_prefix").SetValue("/mnt/../host")
	if _, err := config.HostPrefix(section); err == nil {
		t.Fatal("HostPrefix() accepted a path with parent traversal")
	}
}

func TestHostPathKeepsAbsoluteSourceUnderPrefix(t *testing.T) {
	t.Parallel()

	if got := config.HostPath("/mnt/host", "/sys/block"); got != "/mnt/host/sys/block" {
		t.Fatalf("HostPath() = %q, want /mnt/host/sys/block", got)
	}
}

func TestHostPathFromRestoresHostPath(t *testing.T) {
	t.Parallel()

	got, err := config.HostPathFrom("/mnt/host", "/mnt/host/home/alice/photo.jpg")
	if err != nil {
		t.Fatalf("HostPathFrom() error = %v", err)
	}
	if got != "/home/alice/photo.jpg" {
		t.Fatalf("HostPathFrom() = %q, want /home/alice/photo.jpg", got)
	}
}

func TestHostPathFromAcceptsHostRoot(t *testing.T) {
	t.Parallel()

	got, err := config.HostPathFrom("/mnt/host", "/mnt/host")
	if err != nil {
		t.Fatalf("HostPathFrom() error = %v", err)
	}
	if got != "/" {
		t.Fatalf("HostPathFrom() = %q, want /", got)
	}
}

func TestHostPathFromRejectsSiblingPath(t *testing.T) {
	t.Parallel()

	if _, err := config.HostPathFrom("/mnt/host", "/mnt/hostile/home/alice"); err == nil {
		t.Fatal("HostPathFrom() accepted a sibling path outside host_prefix")
	}
}
