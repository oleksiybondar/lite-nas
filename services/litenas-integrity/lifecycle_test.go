package main

import (
	"context"
	"testing"
)

// Requirements: litenas-integrity/FR-003.
func TestIntegrityLifecycleCreatesAlertForRepeatedFailure(t *testing.T) {
	t.Parallel()
	effect, err := integrityTransition(context.Background(), true, integrityFailure)
	if err != nil {
		t.Fatalf("transition: %v", err)
	}
	if effect != integrityCreate {
		t.Fatalf("effect = %s", effect)
	}
}
