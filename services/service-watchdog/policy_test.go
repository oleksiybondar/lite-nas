package main

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"

	"lite-nas/shared/messaging"
	"lite-nas/shared/systemd"
)

// recordingSystemdCommandRunner captures fixed systemctl arguments.
type recordingSystemdCommandRunner struct {
	args []string
}

// Run records an invocation and returns a controlled failure before probing.
func (r *recordingSystemdCommandRunner) Run(_ context.Context, args ...string) error {
	r.args = args
	return errors.New("controlled failure")
}

// Requirements: security-monitoring/FR-005.
func TestWatchdogDefersToSystemdAutoRestart(t *testing.T) {
	t.Parallel()
	now := time.Now()
	cfg := watchdogConfig{MaxAttempts: 3}
	progress := unitProgress{}
	unit := protectedUnit{Name: "sample.service", ExpectedState: "running", Recover: true}
	if shouldAttempt(now, cfg, unit, systemd.UnitState{ActiveState: "activating", SubState: "auto-restart"}, progress) {
		t.Fatal("attempted during systemd auto-restart")
	}
}

// Requirements: security-monitoring/FR-005.
func TestWatchdogRecoversManualStopImmediately(t *testing.T) {
	t.Parallel()
	now := time.Now()
	cfg := watchdogConfig{MaxAttempts: 3}
	progress := unitProgress{}
	unit := protectedUnit{Name: "sample.service", ExpectedState: "running", Recover: true}
	if !shouldAttempt(now, cfg, unit, systemd.UnitState{ActiveState: "inactive", SubState: "dead"}, progress) {
		t.Fatal("manual stop was not immediately eligible")
	}
}

// Requirements: security-monitoring/FR-005.
func TestWatchdogStopsUnexpectedRunningService(t *testing.T) {
	t.Parallel()
	unit := protectedUnit{Name: "sample.service", ExpectedState: "stopped", Recover: true}
	observed := systemd.UnitState{ActiveState: "active", SubState: "running"}
	if action := correctiveAction(unit, observed); action != "stop" {
		t.Fatalf("corrective action=%q, want stop", action)
	}
}

// Requirements: security-monitoring/FR-005.
func TestWatchdogHonorsAttemptLimit(t *testing.T) {
	t.Parallel()
	now := time.Now()
	cfg := watchdogConfig{MaxAttempts: 3}
	progress := unitProgress{Attempts: 3}
	unit := protectedUnit{Name: "sample.service", ExpectedState: "running", Recover: true}
	if shouldAttempt(now, cfg, unit, systemd.UnitState{ActiveState: "failed"}, progress) {
		t.Fatal("attempt limit bypassed")
	}
}

// Requirements: security-monitoring/FR-005.
func TestWatchdogRejectsMalformedNATSUnit(t *testing.T) {
	t.Parallel()
	envelope := messaging.Envelope{Payload: []byte(`{"version":1,"event_id":"one","unit":"--bad.service","condition":"failed","active_state":"failed","sub_state":"failed","observed_at":"2026-10-26T18:00:00Z"}`)}
	_, err := decodeServiceEvent(envelope, validator.New())
	if err == nil {
		t.Fatal("option-shaped NATS unit accepted")
	}
}

// Requirements: security-monitoring/FR-005.
func TestWatchdogRejectsUnallowlistedRecoveryJob(t *testing.T) {
	t.Parallel()
	jobs := make(chan recoveryIntent, 1)
	results := make(chan recoveryResult, 1)
	jobs <- recoveryIntent{unit: "unlisted.service", action: "start"}
	close(jobs)
	recoverServices(context.Background(), watchdogConfig{Units: map[string]protectedUnit{}}, jobs, results, execSystemdCommandRunner{})
	if result := <-results; result.err == nil {
		t.Fatal("unallowlisted recovery accepted")
	}
}

// Requirements: security-monitoring/FR-005.
func TestWatchdogUsesDirectSystemctlForAllowlistedStart(t *testing.T) {
	t.Parallel()
	runner := &recordingSystemdCommandRunner{}
	jobs := make(chan recoveryIntent, 1)
	results := make(chan recoveryResult, 1)
	jobs <- recoveryIntent{unit: "sample.service", action: "start"}
	close(jobs)
	recoverServices(context.Background(), watchdogConfig{
		Units: map[string]protectedUnit{"sample.service": {Name: "sample.service", ExpectedState: "running", Recover: true}},
	}, jobs, results, runner)
	<-results
	if !reflect.DeepEqual(runner.args, []string{"--system", "start", "--", "sample.service"}) {
		t.Fatalf("systemctl args = %v", runner.args)
	}
}

// Requirements: security-monitoring/FR-005.
func TestWatchdogUsesDirectSystemctlForAllowlistedStop(t *testing.T) {
	t.Parallel()
	runner := &recordingSystemdCommandRunner{}
	jobs := make(chan recoveryIntent, 1)
	results := make(chan recoveryResult, 1)
	jobs <- recoveryIntent{unit: "sample.service", action: "stop"}
	close(jobs)
	recoverServices(context.Background(), watchdogConfig{
		Units: map[string]protectedUnit{"sample.service": {Name: "sample.service", ExpectedState: "stopped", Recover: true}},
	}, jobs, results, runner)
	<-results
	if !reflect.DeepEqual(runner.args, []string{"--system", "stop", "--", "sample.service"}) {
		t.Fatalf("systemctl args = %v", runner.args)
	}
}
