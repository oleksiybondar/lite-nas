package main

import (
	"reflect"
	"testing"

	systemmetricscontract "lite-nas/shared/contracts/systemmetrics"
	"lite-nas/shared/metrics"
)

// Requirements: system-metrics-svc/FR-001, system-metrics-svc/FR-005, system-metrics-svc/IR-002
func TestServicePipelinePublishesSnapshotEvent(t *testing.T) {
	t.Parallel()

	result := runServiceCycleFixture(t)

	if len(result.client.publishCalls) != 1 {
		t.Fatalf("publishCalls = %d, want 1", len(result.client.publishCalls))
	}

	if result.client.publishCalls[0].subject != systemmetricscontract.SnapshotEventSubject {
		t.Fatalf("publish subject = %q, want %q", result.client.publishCalls[0].subject, systemmetricscontract.SnapshotEventSubject)
	}
}

// Requirements: system-metrics-svc/FR-001, system-metrics-svc/FR-005
func TestServicePipelinePublishesSwapUsage(t *testing.T) {
	t.Parallel()

	result := runServiceCycleFixture(t)
	snapshot := extractPublishedSnapshot(t, result.client)

	want := &metrics.MemSample{TotalBytes: 400 * 1024, UsedBytes: 100 * 1024, UsedPct: 25}
	if !reflect.DeepEqual(snapshot.Swap, want) {
		t.Fatalf("swap = %+v, want %+v", snapshot.Swap, want)
	}
}

// Requirements: system-metrics-svc/FR-003, system-metrics-svc/IR-001
func TestServicePipelineStatsRPCReturnsLatestSnapshot(t *testing.T) {
	t.Parallel()

	result := runServiceCycleFixture(t)
	publishedSnapshot := extractPublishedSnapshot(t, result.client)

	snapshotResponse := mustInvokeSnapshotRPC(t, result.server)

	if !snapshotResponse.Available {
		t.Fatal("stats response Available = false, want true")
	}

	if !reflect.DeepEqual(snapshotResponse.Snapshot, publishedSnapshot) {
		t.Fatalf("stats response = %#v, want %#v", snapshotResponse.Snapshot, publishedSnapshot)
	}
}

// Requirements: system-metrics-svc/FR-002, system-metrics-svc/FR-004, system-metrics-svc/IR-001
func TestServicePipelineHistoryRPCReturnsCollectedSnapshot(t *testing.T) {
	t.Parallel()

	result := runServiceCycleFixture(t)
	publishedSnapshot := extractPublishedSnapshot(t, result.client)

	historyResponse := mustInvokeHistoryRPC(t, result.server)

	wantHistory := []metrics.SystemSnapshot{publishedSnapshot}
	if !reflect.DeepEqual(historyResponse.Items, wantHistory) {
		t.Fatalf("history = %#v, want %#v", historyResponse.Items, wantHistory)
	}
}
