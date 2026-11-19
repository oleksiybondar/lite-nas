package main

import (
	"path/filepath"
	"testing"

	"lite-nas/shared/browserauth"
)

// TestModelQueueRestoresUnfinishedJobs verifies persisted model work returns after an API restart.
func TestModelQueueRestoresUnfinishedJobs(t *testing.T) {
	for _, test := range []struct{ table, kind string }{
		{"vector_scan_jobs", "VECTOR"},
		{"translation_scan_jobs", "TRANSLATION"},
	} {
		t.Run(test.kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "moments.db")
			store, err := openGalleryStore(path)
			if err != nil {
				t.Fatal(err)
			}
			router := newRouterWithStore(authStub{session: browserauth.Session{UserID: "alice"}}, "", store)
			galleryID := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
			_, err = store.db.Exec(`INSERT INTO `+test.table+`(id,gallery_id,requested_by,triggered_by,kind,status,created_at) VALUES(?,?,?,?,?,?,?)`, "job", galleryID, "alice", "alice", test.kind, "RUNNING", timestamp())
			if err != nil {
				t.Fatal(err)
			}
			if err := store.close(); err != nil {
				t.Fatal(err)
			}
			store, err = openGalleryStore(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.close() })
			manager := newScanManager(store, authStub{}, fileServiceClient{})
			if err := manager.resumeModelJobs(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(manager.queue) != 1 || manager.queue[0].job.ID != "job" {
				t.Fatalf("restored queue = %+v", manager.queue)
			}
		})
	}
}
