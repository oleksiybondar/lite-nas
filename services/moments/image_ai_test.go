package main

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"
)

const imageAISource = "/home/alice/a.jpg"

func TestImageCaptionManifestOnlyContainsRequestedPhoto(t *testing.T) {
	manager, galleryID := mustCaptionScanFixture(t)
	gallery, err := manager.store.galleryByID(t.Context(), galleryID)
	if err != nil {
		t.Fatal(err)
	}
	paths, err := manager.scanSourcePaths(t.Context(), gallery, scanJob{GalleryID: galleryID, Kind: "CAPTION", Force: true}, "", imageAISource)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(paths, []string{imageAISource}) {
		t.Fatalf("caption sources = %v", paths)
	}
}

func TestImageAIRejectsUnlinkedPhoto(t *testing.T) {
	manager, galleryID := mustCaptionScanFixture(t)
	controller := galleryController{store: manager.store}
	status, ok := controller.authorizeImageAI(t.Context(), galleryID, "", "/home/alice/other.jpg").(interface{ GetStatus() int })
	if !ok || status.GetStatus() != http.StatusNotFound {
		t.Fatalf("unlinked photo returned %v", status)
	}
}

func TestImageTranslationDoesNotProcessOtherCaptions(t *testing.T) {
	manager, galleryID := mustCaptionScanFixture(t)
	manager.places = &cityIndex{messaging: translationTestClient{}}
	manager.seats = make(chan struct{}, 1)
	manager.seats <- struct{}{}
	mustSearchRows(t, manager.store,
		`INSERT INTO media_captions(path,caption,search_key,model,updated_at) VALUES('/home/alice/b.jpg','Another caption','another caption','test','now')`,
		fmt.Sprintf(`INSERT INTO translation_scan_jobs(id,gallery_id,requested_by,triggered_by,kind,force,status,created_at,source_path)
			VALUES('image-job','%s','alice','alice','TRANSLATION',1,'PENDING','now','%s')`, galleryID, imageAISource))
	manager.runTranslationScan(t.Context(), scanJob{ID: "image-job", GalleryID: galleryID, Kind: "TRANSLATION", Force: true}, "alice")
	var status string
	if err := manager.store.db.QueryRowContext(t.Context(), `SELECT status FROM translation_scan_jobs WHERE id='image-job'`).Scan(&status); err != nil || status != "COMPLETED" {
		t.Fatalf("image translation fixture finished with status %q: %v", status, err)
	}
	var translated int
	if err := manager.store.db.QueryRowContext(t.Context(), `SELECT count(*) FROM media_caption_translations WHERE path='/home/alice/b.jpg'`).Scan(&translated); err != nil {
		t.Fatal(err)
	}
	if translated != 0 {
		t.Fatal("translation updated another image")
	}
}
