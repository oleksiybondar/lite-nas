package main

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestBatchContinuesAfterFailedStep verifies one failed kind does not block the next selected kind.
func TestBatchContinuesAfterFailedStep(t *testing.T) {
	store, router := mustSearchFixture(t)
	galleryID := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
	batchID := uuid.NewString()
	_, err := store.db.Exec(`INSERT INTO scan_batches(id,gallery_id,requested_by,created_at,expires_at,status) VALUES(?,?,?,?,?,'READY')`, batchID, galleryID, "alice", timestamp(), time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.db.Exec(`INSERT INTO scan_batch_steps(batch_id,position,kind,force,status) VALUES(?,0,'MEDIA',0,'FAILED'),(?,1,'TRANSLATION',0,'PLANNED')`, batchID, batchID)
	if err != nil {
		t.Fatal(err)
	}
	manager := newScanManager(store, authStub{}, fileServiceClient{})
	if err := manager.advanceBatch(t.Context(), batchID); err != nil {
		t.Fatal(err)
	}
	if len(manager.queue) != 1 || manager.queue[0].job.Kind != "TRANSLATION" {
		t.Fatalf("next queued task = %+v", manager.queue)
	}
}

// TestQueueIncludesPlannedBatchSteps keeps future work visible to the collection owner.
func TestQueueIncludesPlannedBatchSteps(t *testing.T) {
	store, router := mustSearchFixture(t)
	galleryID := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
	batchID := uuid.NewString()
	_, err := store.db.Exec(`INSERT INTO scan_batches(id,gallery_id,requested_by,created_at,expires_at,status) VALUES(?,?,?,?,?,'READY')`, batchID, galleryID, "alice", timestamp(), time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.db.Exec(`INSERT INTO scan_batch_steps(batch_id,position,kind,force,status) VALUES(?,0,'VECTOR',0,'PLANNED')`, batchID)
	if err != nil {
		t.Fatal(err)
	}
	manager := newScanManager(store, authStub{}, fileServiceClient{})
	queue, err := manager.listQueue(t.Context(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if len(queue.Items) != 1 || queue.Items[0].Type != "VECTOR" {
		t.Fatalf("planned queue = %+v", queue.Items)
	}
}

// TestInterruptedBatchRecovery records a failed plan instead of leaving it preparing forever.
func TestInterruptedBatchRecovery(t *testing.T) {
	store, router := mustSearchFixture(t)
	galleryID := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
	batchID := uuid.NewString()
	_, err := store.db.Exec(`INSERT INTO scan_batches(id,gallery_id,requested_by,created_at,expires_at,status) VALUES(?,?,?,?,?,'PREPARING')`, batchID, galleryID, "alice", timestamp(), time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.db.Exec(`INSERT INTO scan_batch_steps(batch_id,position,kind,force,status) VALUES(?,0,'VECTOR',0,'PLANNED')`, batchID)
	if err != nil {
		t.Fatal(err)
	}
	manager := newScanManager(store, authStub{}, fileServiceClient{})
	if err := manager.recoverPreparingBatches(t.Context()); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := store.db.QueryRow(`SELECT status FROM scan_batches WHERE id=?`, batchID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "PARTIAL" {
		t.Fatalf("recovered batch status = %s", status)
	}
}
