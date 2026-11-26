package main

import (
	"reflect"
	"testing"

	sharedconfig "lite-nas/shared/config"
)

// TestIntegrityCheckSpecUsesFixedAIDEInvocation verifies checks run from the background task spec.
func TestIntegrityCheckSpecUsesFixedAIDEInvocation(t *testing.T) {
	service := &integrityService{hostPrefix: sharedconfig.DefaultHostPrefix}
	spec := service.integrityCheckSpec()
	want := []string{aideBinary, "--config=" + aideConfigPath, aideRootPrefixOption + sharedconfig.DefaultHostPrefix, "--check"}
	if spec.Name != sudoBinary || !reflect.DeepEqual(spec.Args, want) {
		t.Fatalf("check command = %q %q, want %q %q", spec.Name, spec.Args, sudoBinary, want)
	}
}

// TestBaselineSpecUsesFixedAIDEInvocation verifies baseline generation uses the same worker command shape.
func TestBaselineSpecUsesFixedAIDEInvocation(t *testing.T) {
	service := &integrityService{hostPrefix: sharedconfig.DefaultHostPrefix}
	spec := service.baselineGenerationSpec()
	want := []string{aideBinary, "--config=" + aideConfigPath, aideRootPrefixOption + sharedconfig.DefaultHostPrefix, "--init"}
	if spec.Name != sudoBinary || !reflect.DeepEqual(spec.Args, want) {
		t.Fatalf("baseline command = %q %q, want %q %q", spec.Name, spec.Args, sudoBinary, want)
	}
}
