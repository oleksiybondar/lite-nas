package backgroundtasks

import (
	"context"
	"errors"
	"testing"
	"time"

	"lite-nas/shared/workers"
)

const printfCommand = "/usr/bin/printf"

// newRunningManager prepares a manager with its command and result workers active.
func newRunningManager(t *testing.T) (*Manager, context.CancelFunc, <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	manager := NewManager(ctx)
	done := make(chan struct{})
	workers.NewBaseWorker(func(workerCtx context.Context) {
		defer close(done)
		manager.Run(workerCtx)
	}).Start(ctx)
	<-manager.Ready()
	t.Cleanup(func() {
		manager.Close()
		cancel()
		<-done
		manager.Wait()
	})
	return manager, cancel, done
}

// mustStartTask submits a trusted test command and fails setup if admission fails.
func mustStartTask(t *testing.T, manager *Manager, spec CommandSpec) Snapshot {
	t.Helper()
	snapshot, err := manager.Start(spec)
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	return snapshot
}

// mustRetryTask starts an expected-success retry attempt.
func mustRetryTask(t *testing.T, manager *Manager, id string) Snapshot {
	t.Helper()
	snapshot, err := manager.Retry(id)
	if err != nil {
		t.Fatalf("Retry() error = %v", err)
	}
	return snapshot
}

// mustWaitForTerminalTask polls until the result consumer records a terminal snapshot.
func mustWaitForTerminalTask(t *testing.T, manager *Manager, id string) Snapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snapshot, err := manager.Status(id)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if snapshot.State != StateQueued && snapshot.State != StateRunning {
			return snapshot
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("task %q did not finish before timeout", id)
	return Snapshot{}
}

// mustWaitForTaskState waits for a task to reach an expected lifecycle precondition.
func mustWaitForTaskState(t *testing.T, manager *Manager, id string, want State) Snapshot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snapshot, err := manager.Status(id)
		if err != nil {
			t.Fatalf("Status() error = %v", err)
		}
		if snapshot.State == want {
			return snapshot
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("task %q did not reach state %q", id, want)
	return Snapshot{}
}

// mustGetTaskSnapshot returns a known task or fails the test setup.
func mustGetTaskSnapshot(t *testing.T, manager *Manager, id string) Snapshot {
	t.Helper()
	snapshot, err := manager.Status(id)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	return snapshot
}

// TestManagerRunsTasksThroughTheWorkerPipeline verifies successful command completion.
// Requirements: shared-background-tasks/FR-002
func TestManagerRunsTasksThroughTheWorkerPipeline(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"task-output"}})
	finished := mustWaitForTerminalTask(t, manager, task.ID)
	if finished.State != StateSucceeded {
		t.Fatalf("State = %q, want %q", finished.State, StateSucceeded)
	}
}

// TestManagerPreservesHumanTaskMetadata verifies task origin details survive status snapshots.
// Requirements: shared-background-tasks/FR-002
func TestManagerPreservesHumanTaskMetadata(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{
		Name: printfCommand, Args: []string{"task-output"},
		Target: "/srv/files", Source: SourceUser, RequestedBy: "alice",
	})
	snapshot := mustGetTaskSnapshot(t, manager, task.ID)
	if snapshot.Target != "/srv/files" || snapshot.Source != SourceUser || snapshot.RequestedBy != "alice" {
		t.Fatalf("metadata = (%q, %q, %q), want (%q, %q, %q)",
			snapshot.Target, snapshot.Source, snapshot.RequestedBy,
			"/srv/files", SourceUser, "alice")
	}
}

// TestManagerRetryUpdatesRequesterMetadata verifies retries identify their current requester.
// Requirements: shared-background-tasks/FR-002
func TestManagerRetryUpdatesRequesterMetadata(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{
		Name: printfCommand, Args: []string{"task-output"},
		Target: "/srv/files", Source: SourceMountEvent,
	})
	mustWaitForTerminalTask(t, manager, task.ID)
	retried, err := manager.RetryWithMetadata(task.ID, SourceUser, "alice")
	if err != nil {
		t.Fatalf("RetryWithMetadata() error = %v", err)
	}
	if retried.Target != task.Target || retried.Source != SourceUser || retried.RequestedBy != "alice" {
		t.Fatalf("retry metadata = (%q, %q, %q), want (%q, %q, %q)",
			retried.Target, retried.Source, retried.RequestedBy,
			task.Target, SourceUser, "alice")
	}
}

// TestManagerPublishesTerminalSnapshots verifies completed tasks flow through the public result pipe.
// Requirements: shared-background-tasks/FR-002
func TestManagerPublishesTerminalSnapshots(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"task-output"}})
	select {
	case result := <-manager.Results():
		if result.ID != task.ID || result.State != StateSucceeded {
			t.Fatalf("terminal result = %+v, want task %q succeeded", result, task.ID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("manager did not publish a terminal result")
	}
}

// TestManagerReturnsCapturedTaskOutput verifies output reaches the pollable result.
// Requirements: shared-background-tasks/FR-002
func TestManagerReturnsCapturedTaskOutput(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"task-output"}})
	finished := mustWaitForTerminalTask(t, manager, task.ID)
	if finished.Output != "task-output" {
		t.Fatalf("Output = %q, want %q", finished.Output, "task-output")
	}
}

// Requirements: shared-background-tasks/FR-002.
// TestManagerFiltersConfiguredSudoAuditNoise verifies task output omits the known container audit warning.
func TestManagerFiltersConfiguredSudoAuditNoise(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	output := "before\n" + suppressedSudoAuditWarning + "\nafter\n"
	task := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{output}})
	finished := mustWaitForTerminalTask(t, manager, task.ID)
	actual := struct {
		State  State
		Output string
	}{finished.State, finished.Output}
	want := struct {
		State  State
		Output string
	}{StateSucceeded, "before\nafter\n"}
	if actual != want {
		t.Fatalf("task result = %+v, want %+v", actual, want)
	}
}

// Requirements: shared-background-tasks/FR-002.
// TestOutputFilterHandlesSplitCRLFWarning verifies filtering spans writer chunks and CRLF endings.
func TestOutputFilterHandlesSplitCRLFWarning(t *testing.T) {
	captured := &boundedOutput{limit: 1024}
	filtered := newFilteredOutputWriter(captured)
	for _, chunk := range []string{
		"before\nsudo: unable to send audit ",
		"message: Operation not permitted\r",
		"\nafter",
	} {
		if _, err := filtered.Write([]byte(chunk)); err != nil {
			t.Fatalf("Write() error = %v", err)
		}
	}
	if err := filtered.Flush(); err != nil {
		t.Fatalf("Flush() error = %v", err)
	}
	if got, _ := captured.snapshot(); got != "before\nafter" {
		t.Fatalf("filtered output = %q, want %q", got, "before\nafter")
	}
}

// Requirements: shared-background-tasks/FR-002.
// TestOutputFilterPreservesNearMatches ensures unrelated output is not suppressed.
func TestOutputFilterPreservesNearMatches(t *testing.T) {
	captured := &boundedOutput{limit: 1024}
	filtered := newFilteredOutputWriter(captured)
	input := suppressedSudoAuditWarning + " but another error occurred\n"
	if _, err := filtered.Write([]byte(input)); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	if err := filtered.Flush(); err != nil {
		t.Fatalf("Flush() error = %v", err)
	}
	if got, _ := captured.snapshot(); got != input {
		t.Fatalf("filtered output = %q, want unchanged %q", got, input)
	}
}

// TestManagerRejectsExclusiveWorkWhileBusy verifies atomic exclusive admission.
func TestManagerRejectsExclusiveWorkWhileBusy(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{Name: "/usr/bin/sleep", Args: []string{"30"}})
	_ = mustWaitForTaskState(t, manager, task.ID, StateRunning)
	_, err := manager.StartExclusive(CommandSpec{Name: printfCommand, Args: []string{"blocked"}})
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("StartExclusive() error = %v, want %v", err, ErrBusy)
	}
}

// TestManagerRejectsExclusiveWorkWhileQueued verifies pending scheduled work blocks manual admission.
func TestManagerRejectsExclusiveWorkWhileQueued(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	manager := NewManager(ctx)
	mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"scheduled"}})
	_, err := manager.StartExclusive(CommandSpec{Name: printfCommand, Args: []string{"manual"}})
	manager.Close()
	cancel()
	if !errors.Is(err, ErrBusy) {
		t.Fatalf("StartExclusive() error = %v, want %v", err, ErrBusy)
	}
}

// TestManagerListsQueuedAndRunningTasks verifies active task snapshots include in-flight output state.
func TestManagerListsQueuedAndRunningTasks(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	running := mustStartTask(t, manager, CommandSpec{Name: "/usr/bin/sleep", Args: []string{"30"}})
	_ = mustWaitForTaskState(t, manager, running.ID, StateRunning)
	queued := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"queued"}})
	active := manager.Active()
	if len(active) != 2 {
		t.Fatalf("Active() returned %d tasks, want 2", len(active))
	}
	ids := map[string]bool{active[0].ID: true, active[1].ID: true}
	if !ids[running.ID] || !ids[queued.ID] {
		t.Fatalf("Active() returned IDs %q and %q, want %q and %q", active[0].ID, active[1].ID, running.ID, queued.ID)
	}
}

// TestManagerClearsOnlySelectedTask verifies clearing one result preserves other terminal snapshots.
func TestManagerClearsOnlySelectedTask(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	first := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"first"}})
	_ = mustWaitForTerminalTask(t, manager, first.ID)
	second := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"second"}})
	_ = mustWaitForTerminalTask(t, manager, second.ID)
	if err := manager.Clear(first.ID); err != nil {
		t.Fatalf("Clear() error = %v", err)
	}
	_, firstErr := manager.Status(first.ID)
	_, secondErr := manager.Status(second.ID)
	actual := [2]bool{errors.Is(firstErr, ErrNotFound), secondErr == nil}
	want := [2]bool{true, true}
	if actual != want {
		t.Fatalf("task availability after clear = %v, want %v", actual, want)
	}
}

// TestManagerRejectsClearWhileAnyTaskIsActive verifies history cannot be cleared while work is pending.
func TestManagerRejectsClearWhileAnyTaskIsActive(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{Name: "/usr/bin/sleep", Args: []string{"30"}})
	_ = mustWaitForTaskState(t, manager, task.ID, StateRunning)
	if err := manager.Clear(task.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("Clear() error = %v, want %v", err, ErrBusy)
	}
}

// TestManagerCancelsOneActiveTask verifies task cancellation is independent of manager shutdown.
func TestManagerCancelsOneActiveTask(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{Name: "/usr/bin/sleep", Args: []string{"30"}})
	_ = mustWaitForTaskState(t, manager, task.ID, StateRunning)
	if err := manager.Cancel(task.ID); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	if got := mustWaitForTerminalTask(t, manager, task.ID).State; got != StateCancelled {
		t.Fatalf("task state = %q, want %q", got, StateCancelled)
	}
}

// TestManagerBoundsCapturedOutput verifies that task output is retained as a bounded tail.
// Requirements: shared-background-tasks/FR-002
func TestManagerBoundsCapturedOutput(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"abcdefghijk"}, OutputLimit: 8})
	finished := mustWaitForTerminalTask(t, manager, task.ID)
	actual := struct {
		Output    string
		Truncated bool
	}{Output: finished.Output, Truncated: finished.OutputTruncated}
	want := struct {
		Output    string
		Truncated bool
	}{Output: "defghijk", Truncated: true}
	if actual != want {
		t.Fatalf("bounded output = %+v, want %+v", actual, want)
	}
}

// TestManagerRetryCreatesANewAttempt verifies retry preserves attempt identity boundaries.
// Requirements: shared-background-tasks/FR-003
func TestManagerRetryCreatesANewAttempt(t *testing.T) {
	manager, _, _ := newRunningManager(t)
	first := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"retry"}})
	_ = mustWaitForTerminalTask(t, manager, first.ID)
	second := mustRetryTask(t, manager, first.ID)
	if first.ID == second.ID {
		t.Fatalf("retry task ID = %q, want a new task ID", second.ID)
	}
}

// TestManagerRejectsTasksWhenTheBoundedInputQueueIsFull verifies explicit backpressure.
// Requirements: shared-background-tasks/RR-001
func TestManagerRejectsTasksWhenTheBoundedInputQueueIsFull(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	manager := NewManager(ctx)
	for range defaultQueueCapacity {
		mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"queued"}})
	}
	_, err := manager.Start(CommandSpec{Name: printfCommand, Args: []string{"overflow"}})
	if !errors.Is(err, ErrQueueFull) {
		t.Fatalf("Start() error = %v, want %v", err, ErrQueueFull)
	}
	manager.Close()
	cancel()
	manager.Run(ctx)
	manager.Wait()
}

// TestManagerMarksQueuedTasksCancelledDuringShutdown verifies queued work is accounted for.
// Requirements: shared-background-tasks/RR-002
func TestManagerMarksQueuedTasksCancelledDuringShutdown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	manager := NewManager(ctx)
	task := mustStartTask(t, manager, CommandSpec{Name: printfCommand, Args: []string{"queued"}})
	cancel()
	manager.Close()
	manager.Run(ctx)
	manager.Wait()
	finished := mustGetTaskSnapshot(t, manager, task.ID)
	if finished.State != StateCancelled {
		t.Fatalf("State = %q, want %q", finished.State, StateCancelled)
	}
}

// TestManagerCancelsTheActiveCommand verifies parent cancellation reaches a running process.
// Requirements: shared-background-tasks/RR-002
func TestManagerCancelsTheActiveCommand(t *testing.T) {
	manager, cancel, _ := newRunningManager(t)
	task := mustStartTask(t, manager, CommandSpec{Name: "/usr/bin/sleep", Args: []string{"30"}})
	_ = mustWaitForTaskState(t, manager, task.ID, StateRunning)
	cancel()
	manager.Close()
	manager.Wait()
	finished := mustGetTaskSnapshot(t, manager, task.ID)
	if finished.State != StateCancelled {
		t.Fatalf("State = %q, want %q", finished.State, StateCancelled)
	}
}

// TestManagerCancelsAnActiveCommandWhenTheRunContextEnds verifies the worker lifecycle owns active command cancellation.
func TestManagerCancelsAnActiveCommandWhenTheRunContextEnds(t *testing.T) {
	manager := NewManager(context.Background())
	runCtx, cancelRun := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		manager.Run(runCtx)
		close(runDone)
	}()
	<-manager.Ready()
	task := mustStartTask(t, manager, CommandSpec{Name: "/usr/bin/sleep", Args: []string{"30"}})
	_ = mustWaitForTaskState(t, manager, task.ID, StateRunning)
	cancelRun()
	manager.Close()
	<-runDone
	manager.Wait()
	if got := mustGetTaskSnapshot(t, manager, task.ID).State; got != StateCancelled {
		t.Fatalf("task state = %q, want %q", got, StateCancelled)
	}
}
