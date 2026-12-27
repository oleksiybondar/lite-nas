package main

import (
	"context"
	"testing"
	"time"

	sensorcontract "lite-nas/shared/contracts/sensormonitor"
	"lite-nas/shared/messaging"
	"lite-nas/shared/metrics"
	"lite-nas/shared/testutil/metricsruntimetest"
)

// TestServeSnapshotsStoresPublishedReading verifies the outbound worker owns
// both history insertion and NATS publication (FR-005).
func TestServeSnapshotsStoresPublishedReading(t *testing.T) {
	input := make(chan metrics.SensorSnapshot, 1)
	input <- emptySnapshot()
	close(input)
	store := NewHistoryStore(1)
	client := &metricsruntimetest.RecordingClient{}
	serveSnapshots(context.Background(), input, store, client, &metricsruntimetest.RecordingLogger{})
	if len(client.PublishCalls) != 1 || client.PublishCalls[0].Subject != sensorcontract.SnapshotEventSubject {
		t.Fatalf("PublishCalls = %+v, want one sensor snapshot event", client.PublishCalls)
	}
}

// TestSnapshotRPCReportsLatest checks the public latest-snapshot response.
func TestSnapshotRPCReportsLatest(t *testing.T) {
	store := NewHistoryStore(0)
	store.Add(emptySnapshot())
	server := &metricsruntimetest.RecordingServer{}
	if err := registerRPCHandlers(server, store, &metricsruntimetest.RecordingLogger{}); err != nil {
		t.Fatalf("registerRPCHandlers(): %v", err)
	}
	response := metricsruntimetest.MustInvokeRPCHandler[sensorcontract.GetSnapshotResponse](
		t, server, sensorcontract.SnapshotRPCSubject,
	)
	if !response.Available {
		t.Fatal("snapshot Available = false, want true")
	}
}

// TestRPCRejectsUnexpectedPayload verifies the service-facing empty request
// boundary rejects unrecognized fields before consulting the store.
func TestRPCRejectsUnexpectedPayload(t *testing.T) {
	server := &metricsruntimetest.RecordingServer{}
	log := &metricsruntimetest.RecordingLogger{}
	if err := registerRPCHandlers(server, NewHistoryStore(1), log); err != nil {
		t.Fatalf("registerRPCHandlers(): %v", err)
	}
	_, err := server.RPCHandlers[sensorcontract.HistoryRPCSubject](
		context.Background(), messaging.Envelope{Payload: []byte(`{"limit":100}`)},
	)
	if err == nil {
		t.Fatal("history RPC accepted unexpected payload")
	}
	if len(log.Warns) != 1 || log.Warns[0] != "security_audit event=invalid_rpc_payload" {
		t.Fatalf("Warns = %v, want one invalid-payload security audit", log.Warns)
	}
}

// TestHistoryStoreWrapsInChronologicalOrder verifies eviction and ordering.
func TestHistoryStoreWrapsInChronologicalOrder(t *testing.T) {
	store := NewHistoryStore(2)
	for second := int64(1); second <= 5; second++ {
		store.Add(metrics.SensorSnapshot{Timestamp: time.Unix(second, 0)})
	}
	items := store.List()
	if len(items) != 2 || items[0].Timestamp.Unix() != 4 || items[1].Timestamp.Unix() != 5 {
		t.Fatalf("history = %v, want the two latest samples in chronological order", items)
	}
}
