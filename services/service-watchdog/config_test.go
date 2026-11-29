package main

import (
	"testing"

	"lite-nas/shared/fileio"
)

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
