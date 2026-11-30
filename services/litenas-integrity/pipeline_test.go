package main

import (
	"context"
	"errors"
	"testing"
	"time"

	serviceconfig "lite-nas/services/litenas-integrity/config"
	servicemodules "lite-nas/services/litenas-integrity/modules"
	backgroundtasks "lite-nas/shared/backgroundtasks"
	sharedconfig "lite-nas/shared/config"
	loggingmanagercontract "lite-nas/shared/contracts/loggingmanager"
	sharedlogger "lite-nas/shared/logger"
	sharedmodules "lite-nas/shared/modules"
	"lite-nas/shared/testutil/messagingtest"
	sharedworkers "lite-nas/shared/workers"
)

// Requirements: litenas-integrity/FR-001, litenas-integrity/FR-002.
// TestPollIntegrityChecksSubmitsScheduledTask verifies timer checks enter the shared task manager.
func TestPollIntegrityChecksSubmitsScheduledTask(t *testing.T) {
	ticks := make(chan struct{}, 1)
	ticks <- struct{}{}
	close(ticks)
	service := newTestIntegrityService(&integrityRunner{}, integrityClient{})
	attachUnstartedTaskManager(t, service)
	pollIntegrityChecks(t.Context(), ticks, service, sharedlogger.NewNop())
	active := service.tasks.Active()
	if len(active) != 1 || active[0].Kind != aideCheckTaskKind {
		t.Fatalf("active scheduled tasks = %+v, want one queued AIDE check", active)
	}
}

// Requirements: litenas-integrity/FR-001, litenas-integrity/FR-002.
// TestScheduledIntegrityPollRejectsOverlappingTasks verifies AIDE timer ticks do not queue behind active work.
func TestScheduledIntegrityPollRejectsOverlappingTasks(t *testing.T) {
	ticks := make(chan struct{}, 2)
	ticks <- struct{}{}
	ticks <- struct{}{}
	close(ticks)
	service := newTestIntegrityService(&integrityRunner{}, integrityClient{})
	attachUnstartedTaskManager(t, service)
	pollIntegrityChecks(t.Context(), ticks, service, sharedlogger.NewNop())
	if got := len(service.tasks.Active()); got != 1 {
		t.Fatalf("active scheduled task count = %d, want one AIDE check", got)
	}
}

// Requirements: litenas-integrity/FR-001.
// TestPollIntegrityChecksStopsOnCancellation verifies shutdown exits the timer worker.
func TestPollIntegrityChecksClosesOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	pollIntegrityChecks(ctx, make(chan struct{}), newTestIntegrityService(&integrityRunner{}, integrityClient{}), sharedlogger.NewNop())
}

// Requirements: litenas-integrity/FR-002, litenas-integrity/FR-003.
// TestReportIntegrityChecksAppliesResult verifies the consumer preserves alert
// lifecycle behavior for a queued failed check.
func TestReportIntegrityChecksAppliesResult(t *testing.T) {
	results := make(chan checkResult, 1)
	results <- checkResult{Status: checkStatusFailure, Output: "drift"}
	close(results)
	service := newTestIntegrityService(&integrityRunner{}, integrityClient{
		publish: func(string, any) error { return nil },
	})
	reportIntegrityChecks(t.Context(), results, service)
	if len(service.active) == 0 {
		t.Fatal("failed check did not open an incident")
	}
}

// Requirements: litenas-integrity/FR-008.
// TestOnDemandIntegrityTaskWritesToTheResultChannel verifies manager snapshots enter the reporter result pipe.
func TestOnDemandIntegrityTaskWritesToTheResultChannel(t *testing.T) {
	results := make(chan checkResult, 1)
	snapshots := make(chan backgroundtasks.Snapshot, 1)
	exitCode := 0
	snapshots <- backgroundtasks.Snapshot{State: backgroundtasks.StateSucceeded, ExitCode: &exitCode, Output: "clean"}
	close(snapshots)
	forwardIntegrityTaskResults(snapshots, results, newTestIntegrityService(&integrityRunner{}, integrityClient{}))
	if got := (<-results).Status; got != checkStatusNormal {
		t.Fatalf("on-demand result status = %v, want normal", got)
	}
}

// Requirements: litenas-integrity/FR-008.
// TestOnDemandIntegrityFindingWritesToTheResultChannel verifies AIDE findings enter the reporter pipeline.
func TestOnDemandIntegrityFindingWritesToTheResultChannel(t *testing.T) {
	results := make(chan checkResult, 1)
	snapshots := make(chan backgroundtasks.Snapshot, 1)
	exitCode := 1
	snapshots <- backgroundtasks.Snapshot{State: backgroundtasks.StateFailed, ExitCode: &exitCode, Output: "drift"}
	close(snapshots)
	forwardIntegrityTaskResults(snapshots, results, newTestIntegrityService(&integrityRunner{}, integrityClient{}))
	if got := (<-results).Status; got != checkStatusFailure {
		t.Fatalf("on-demand result status = %v, want failure", got)
	}
}

// Requirements: litenas-integrity/FR-006, litenas-integrity/FR-008.
// TestOnDemandIntegrityFailureProducesPopulatedAlert verifies empty AIDE output still creates a detailed alert through the reporter.
func TestOnDemandIntegrityFailureProducesPopulatedAlert(t *testing.T) {
	exitCode := 1
	snapshots := make(chan backgroundtasks.Snapshot, 1)
	snapshots <- backgroundtasks.Snapshot{
		State: backgroundtasks.StateFailed, ExitCode: &exitCode, Error: "exit status 1",
	}
	close(snapshots)
	results := make(chan checkResult, 1)
	forwardIntegrityTaskResults(snapshots, results, newTestIntegrityService(&integrityRunner{}, integrityClient{}))
	close(results)

	var alert loggingmanagercontract.AlertPayload
	service := newTestIntegrityService(&integrityRunner{}, integrityClient{
		publish: func(_ string, payload any) error {
			alert = payload.(loggingmanagercontract.AlertPayload)
			return nil
		},
	})
	reportIntegrityChecks(t.Context(), results, service)

	got := [2]string{alert.Message, alert.TriggerValue}
	want := [2]string{"AIDE integrity check failed: exit status 1", "AIDE integrity check failed: exit status 1"}
	if got != want {
		t.Fatalf("on-demand failure alert details = %q, want %q", got, want)
	}
}

// Requirements: litenas-integrity/FR-008.
// TestCancelledOnDemandIntegrityTaskWritesToTheResultChannel verifies cancellation remains observable to the reporter.
func TestCancelledOnDemandIntegrityTaskWritesToTheResultChannel(t *testing.T) {
	results := make(chan checkResult, 1)
	snapshots := make(chan backgroundtasks.Snapshot, 1)
	snapshots <- backgroundtasks.Snapshot{State: backgroundtasks.StateCancelled}
	close(snapshots)
	forwardIntegrityTaskResults(snapshots, results, newTestIntegrityService(&integrityRunner{}, integrityClient{}))
	if got := (<-results).Status; got != checkStatusCancelled {
		t.Fatalf("on-demand result status = %v, want cancelled", got)
	}
}

// TestOnDemandAIDEExecutionFailureRaisesAnIncident verifies invocation failures use the alert reporter.
// Requirements: litenas-integrity/FR-006, litenas-integrity/FR-008
func TestOnDemandAIDEExecutionFailureRaisesAnIncident(t *testing.T) {
	service := newTestIntegrityService(&integrityRunner{}, integrityClient{
		publish: func(string, any) error { return nil },
	})
	result := integrityTaskResult(backgroundtasks.Snapshot{State: backgroundtasks.StateFailed, Error: "permission denied"})
	service.applyCheckResult(t.Context(), result)
	if len(service.active) == 0 {
		t.Fatal("failed on-demand AIDE invocation did not open an incident")
	}
}

// Requirements: litenas-integrity/FR-001.
// TestRunWithDependenciesClosesWorkersOnCancellation verifies runtime wiring
// returns after a canceled service context and its reporter exits.
func TestRunWithDependenciesClosesWorkersOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := runWithDependencies(ctx, "/tmp/config", "integrity",
		func(string, string) (servicemodules.Infra, error) { return newPipelineTestInfra(t), nil },
		func(interval time.Duration, capacity int) (sharedworkers.TimerWorker, <-chan struct{}, error) {
			return sharedworkers.NewPollingTimerWorker(interval, capacity)
		})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("runWithDependencies() error = %v, want context canceled", err)
	}
}

// newPipelineTestInfra assembles runtime-owned dependencies without a NATS connection.
func newPipelineTestInfra(t *testing.T) servicemodules.Infra {
	t.Helper()
	_, tokenManager := mustAuthRefreshInfra(t, integrityClient{})
	authTimer, authTicks, err := sharedworkers.NewPollingTimerWorker(time.Hour, 1)
	if err != nil {
		t.Fatalf("NewPollingTimerWorker() error = %v", err)
	}
	return servicemodules.Infra{
		CoreClientAuthInfra: sharedmodules.CoreClientAuthInfra{
			CoreInfra: sharedmodules.CoreInfra{
				Logger: sharedlogger.NewNop(), Client: integrityClient{}, Server: &messagingtest.RecordingServer{},
			},
			AuthTokenManager: tokenManager,
			AuthRefreshTimer: authTimer,
			AuthRefreshTicks: authTicks,
		},
		Config: serviceconfig.Config{AIDE: serviceconfig.AIDEConfig{
			Schedule: time.Hour, HostPrefix: sharedconfig.DefaultHostPrefix,
		}},
	}
}
