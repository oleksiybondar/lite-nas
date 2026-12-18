package main

import (
	"net/http"
	"testing"

	"lite-nas/shared/browserauth"
	contract "lite-nas/shared/contracts/moments"
)

// mustVisibleQueueFixture returns pending, running, and planned jobs across gallery access levels.
func mustVisibleQueueFixture(t *testing.T) (contract.QueueListResponse, map[string]bool) {
	t.Helper()
	store, ownerRouter := mustSearchFixture(t)
	auth := authStub{session: browserauth.Session{UserID: "bob"}}
	manager := newScanManager(store, auth, fileServiceClient{})
	visible := map[string]bool{}
	for _, access := range []string{"owned", "public", "shared", "private"} {
		id := mustNamedGallery(t, ownerRouter, "COLLECTION", access, "")
		owner := "alice"
		if access == "owned" {
			owner = "bob"
		}
		visibility := "PRIVATE"
		if access == "public" {
			visibility = "PUBLIC"
		}
		if _, err := store.db.Exec(`UPDATE galleries SET owner_id=?,visibility=? WHERE id=?`, owner, visibility, id); err != nil {
			t.Fatal(err)
		}
		if access == "shared" {
			if _, err := store.db.Exec(`INSERT INTO gallery_shares(gallery_id,user_id,created_at) VALUES(?,'bob',?)`, id, timestamp()); err != nil {
				t.Fatal(err)
			}
		}
		if access != "private" {
			visible[id] = true
		}
		job, err := manager.startVector(id, owner, owner)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := manager.popQueuedTask(job.ID); !ok {
			t.Fatalf("vector task %s was not queued", job.ID)
		}
		manager.active[id] = &activeScan{jobID: job.ID, kind: job.Kind}
		if _, err := manager.startTranslation(id, owner, owner, false); err != nil {
			t.Fatal(err)
		}
		if _, err := store.db.Exec(`INSERT INTO scan_batches(id,gallery_id,requested_by,created_at,expires_at,status)
			VALUES(?,?,?,?,?,'READY')`, id, id, owner, timestamp(), timestamp()); err != nil {
			t.Fatal(err)
		}
		if _, err := store.db.Exec(`INSERT INTO scan_batch_steps(batch_id,position,kind,force,status)
			VALUES(?,0,'VECTOR',0,'PLANNED')`, id); err != nil {
			t.Fatal(err)
		}
	}

	router := newRouterWithScanManager(auth, "", store, fileServiceClient{}, "", "", nil, manager)
	body := mustGalleryRequest(t, router, http.MethodGet, "/api/moments/queue", "", http.StatusOK)
	queue := mustGalleryJSON[struct {
		Data contract.QueueListResponse `json:"data"`
	}](t, body).Data
	return queue, visible
}

// TestQueueListUsesGalleryAccess verifies pending, running, and planned tasks follow gallery visibility.
func TestQueueListUsesGalleryAccess(t *testing.T) {
	queue, visible := mustVisibleQueueFixture(t)
	if len(queue.Items) != 2*len(visible) || len(queue.Running) != len(visible) {
		t.Fatalf("unexpected queue counts: pending and planned=%d running=%d", len(queue.Items), len(queue.Running))
	}
	for _, entries := range [][]contract.QueueEntry{queue.Items, queue.Running} {
		for _, entry := range entries {
			if !visible[entry.GalleryID] {
				t.Fatalf("queue exposed a task for an unreadable gallery: %+v", entry)
			}
		}
	}
}

func TestQueueEntriesIncludeWorker(t *testing.T) {
	// moments-backend/IR-005: worker identity is present for every queue state.
	queue, _ := mustVisibleQueueFixture(t)
	for _, entries := range [][]contract.QueueEntry{queue.Items, queue.Running} {
		for _, entry := range entries {
			want := "vectors"
			if entry.Type == "TRANSLATION" {
				want = "translate"
			}
			if entry.Worker != want {
				t.Fatalf("entry %s worker = %q, want %q", entry.ID, entry.Worker, want)
			}
		}
	}
}

// TestQueueClearRequiresAdministrator verifies that queue read access grants no clear permission.
func TestQueueClearRequiresAdministrator(t *testing.T) {
	store, _ := mustSearchFixture(t)
	auth := authStub{session: browserauth.Session{UserID: "bob"}}
	manager := newScanManager(store, auth, fileServiceClient{})
	router := newRouterWithScanManager(auth, "", store, fileServiceClient{}, "", "", nil, manager)
	mustGalleryRequest(t, router, http.MethodDelete, "/api/moments/queue", "", http.StatusForbidden)
}
