package main

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"lite-nas/shared/eventmanager"
	"lite-nas/shared/logger"
	"lite-nas/shared/systemd"
)

// TestWatchdogSnapshotBatchesConfiguredTargets verifies one runtime read and one
// enablement read regardless of the ordering or aliases in the response.
func TestWatchdogSnapshotBatchesConfiguredTargets(t *testing.T) {
	names := []string{"alias.service", "missing.service", "stopped.service"}
	enablementNames := []string{"alias.service", "stopped.service"}
	calls := 0
	snapshot, err := readWatchdogSnapshot(context.Background(), names, enablementNames, func(_ context.Context, args ...string) ([]byte, error) {
		calls++
		switch calls {
		case 1:
			if args[1] != "show" || !slices.Equal(args[len(args)-len(names):], names) {
				t.Fatalf("runtime args = %v", args)
			}
			return []byte("Id=stopped.service\nNames=stopped.service\nLoadState=loaded\nActiveState=inactive\nSubState=dead\n\n" +
				"Id=missing.service\nNames=missing.service\nLoadState=not-found\nActiveState=inactive\nSubState=dead\n\n" +
				"Id=canonical.service\nNames=canonical.service alias.service\nLoadState=loaded\nActiveState=active\nSubState=running\n"), nil
		case 2:
			if args[1] != "list-unit-files" || !slices.Equal(args[len(args)-len(enablementNames):], enablementNames) {
				t.Fatalf("enablement args = %v", args)
			}
			return []byte("stopped.service disabled enabled\nalias.service alias -\n"), nil
		default:
			t.Fatalf("unexpected extra status call: %v", args)
			return nil, nil
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(snapshot.states) != 2 || snapshot.states["alias.service"].ActiveState != "active" ||
		snapshot.states["stopped.service"].ActiveState != "inactive" || snapshot.enablement["alias.service"] != "alias" ||
		snapshot.enablement["stopped.service"] != "disabled" {
		t.Fatalf("calls = %d, snapshot = %+v", calls, snapshot)
	}
}

// TestWatchdogSnapshotKeepsRuntimeOnEnablementFailure verifies that the two
// observations can fail independently without inventing an enablement state.
func TestWatchdogSnapshotKeepsRuntimeOnEnablementFailure(t *testing.T) {
	names := []string{"example.service"}
	snapshot, err := readWatchdogSnapshot(context.Background(), names, names, func(_ context.Context, args ...string) ([]byte, error) {
		if args[1] == "show" {
			return []byte("Id=example.service\nLoadState=loaded\nActiveState=active\nSubState=running\n"), nil
		}
		return nil, errors.New("unit-file listing failed")
	})
	if err == nil || snapshot.states["example.service"].ActiveState != "active" || snapshot.enablement != nil {
		t.Fatalf("snapshot = %+v, error = %v", snapshot, err)
	}
}

// TestWatchdogSnapshotOnlyActsOnObservedTargets checks that missing and
// unconfigured units cannot generate recovery jobs.
func TestWatchdogSnapshotOnlyActsOnObservedTargets(t *testing.T) {
	cfg := watchdogConfig{MaxAttempts: 3, Backoff: time.Minute, Units: map[string]protectedUnit{
		"failed.service":  {Name: "failed.service", Recover: true, ExpectedState: "running"},
		"missing.service": {Name: "missing.service", Recover: true, ExpectedState: "running"},
	}}
	snapshot := watchdogSnapshot{states: map[string]systemd.UnitState{
		"failed.service":  {Unit: "failed.service", ActiveState: "failed", SubState: "failed"},
		"foreign.service": {Unit: "foreign.service", ActiveState: "failed", SubState: "failed"},
	}}
	jobs := make(chan recoveryIntent, 3)
	effects := make(chan securityEffect, 3)
	progress := map[string]unitProgress{"missing.service": {StateIncident: true, StateMatchingSince: time.Now().Add(-time.Minute)}}
	applyWatchdogSnapshot(context.Background(), cfg, []string{"failed.service", "missing.service"}, snapshot,
		progress, jobs, effects, eventmanager.NewManager(0), logger.NewNop())

	if len(jobs) != 1 || len(effects) != 1 {
		t.Fatalf("got %d recovery jobs and %d effects, want one of each", len(jobs), len(effects))
	}
	if job := <-jobs; job.unit != "failed.service" || job.action != "start" {
		t.Fatalf("unexpected recovery job: %+v", job)
	}
	if state := progress["missing.service"]; !state.StateIncident || !state.StateMatchingSince.IsZero() {
		t.Fatalf("missing unit incident changed unexpectedly: %+v", state)
	}
}

// TestWatchdogNormalizesFromFreshSnapshot confirms both incident types can
// normalize from the same observation when the quiet period has passed.
func TestWatchdogNormalizesFromFreshSnapshot(t *testing.T) {
	unit := protectedUnit{Name: "example.service", ExpectedState: "running", ExpectedEnablement: "enabled"}
	now := time.Now()
	since := now.Add(-normalizationStablePeriod)
	state := unitProgress{
		StateIncident: true, StateEventID: "runtime", StateMatchingSince: since,
		EnablementIncident: true, EnablementEventID: "enablement", EnablementMatchingSince: since,
	}
	effects := make(chan securityEffect, 2)
	observed := systemd.UnitState{Unit: unit.Name, ActiveState: "active", SubState: "running"}
	state = normalizeStableIncident(unit, observed, "enabled", state, effects, now)
	if state.StateIncident || state.EnablementIncident || len(effects) != 2 {
		t.Fatalf("state = %+v, effects = %d", state, len(effects))
	}
}
