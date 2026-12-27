package main

import (
	"testing"

	"gopkg.in/ini.v1"

	"lite-nas/shared/fileio"
)

// TestWatchdogEscapedUnitPolicy verifies systemd escapes survive INI parsing.
// Requirements: security-monitoring/FR-005.
func TestWatchdogEscapedUnitPolicy(t *testing.T) {
	const unit = `systemd-fsck@dev-disk-by\x2duuid-4DE9\x2d3F40.service`
	policy, err := ini.Load([]byte("[watchdog]\nunits=" + unit + "\n[unit." + unit + "]\nexpected_state=running\nrecover=true\ncritical=false\n"))
	if err != nil {
		t.Fatal(err)
	}
	units, err := loadWatchdogUnits(policy, policy.Section("watchdog"))
	if err != nil {
		t.Fatal(err)
	}
	if got := units[unit].Name; got != unit {
		t.Fatalf("protected unit = %q, want %q", got, unit)
	}
}

// TestPackagedWatchdogPolicyLoads verifies the shipped protected-unit list and
// policy sections stay in sync with the parser before any privileged start.
// Requirements: security-monitoring/FR-005.
func TestPackagedWatchdogPolicyLoads(t *testing.T) {
	reader, err := fileio.NewFileReader("../../configs/etc/lite-nas/service-watchdog.conf")
	if err != nil {
		t.Fatal(err)
	}
	policyReader, err := fileio.NewFileReader("../../configs/etc/lite-nas/service-watchdog-policy.conf")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := loadWatchdogConfig(reader, policyReader)
	if err != nil {
		t.Fatalf("load packaged policy: %v", err)
	}
	if len(cfg.Units) != 23 {
		t.Fatalf("packaged protected units = %d, want 23", len(cfg.Units))
	}
}
