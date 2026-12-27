package main

import (
	"testing"

	"github.com/google/uuid"
)

// TestAutomaticPassContinuesAfterMediaFailure ensures one inaccessible gallery cannot starve later work.
func TestAutomaticPassContinuesAfterMediaFailure(t *testing.T) {
	store, _ := mustSearchFixture(t)
	first, second := uuid.NewString(), uuid.NewString()
	for _, item := range []struct{ id, name string }{{first, "First"}, {second, "Second"}} {
		if _, err := store.db.Exec(`INSERT INTO galleries(id,type,name,owner_id,visibility,upload_directory,created_at,updated_at) VALUES(?,'ALBUM',?,'alice','PRIVATE','/home/alice/photos',?,?)`, item.id, item.name, timestamp(), timestamp()); err != nil {
			t.Fatal(err)
		}
	}
	manager := newScanManager(store, authStub{}, fileServiceClient{}, &cityIndex{embeddingScript: "/missing/embed_text.py"})
	manager.automaticMedia = true
	manager.automaticVectors = true
	if err := manager.processAutomaticSearch(t.Context()); err != nil {
		t.Fatal(err)
	}
	queued := make(map[string]bool)
	for _, task := range manager.queue {
		if task.job.Kind == "VECTOR" {
			queued[task.job.GalleryID] = true
		}
	}
	if !queued[first] || !queued[second] {
		t.Fatalf("automatic vector galleries = %v", queued)
	}
}

// TestAutomaticPassOrdersModels queues translations before vectors for one gallery.
func TestAutomaticPassOrdersModels(t *testing.T) {
	store, router := mustSearchFixture(t)
	galleryID := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
	manager := newScanManager(store, authStub{}, fileServiceClient{}, &cityIndex{
		embeddingScript: "/missing/embed_text.py",
		messaging:       translationTestClient{},
	})
	manager.automaticTranslations = true
	manager.automaticVectors = true
	if err := manager.processAutomaticSearch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(manager.queue) != 2 || manager.queue[0].job.Kind != "TRANSLATION" || manager.queue[1].job.Kind != "VECTOR" {
		t.Fatalf("automatic queue for %s = %+v", galleryID, manager.queue)
	}
}

// TestAutomaticVectorQueuesBehindMedia verifies an active media pass does not discard later vector work.
func TestAutomaticVectorQueuesBehindMedia(t *testing.T) {
	store, router := mustSearchFixture(t)
	galleryID := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
	manager := newScanManager(store, authStub{}, fileServiceClient{}, &cityIndex{embeddingScript: "/missing/embed_text.py"})
	manager.active[galleryID] = &activeScan{jobID: "media-job", kind: "MEDIA"}
	manager.automaticVectors = true
	if err := manager.processAutomaticSearch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(manager.queue) != 1 || manager.queue[0].job.Kind != "VECTOR" {
		t.Fatalf("queue behind media = %+v", manager.queue)
	}
}
