package main

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lite-nas/shared/browserauth"
)

// translationTestClient supplies deterministic model replies without a NATS server.
type translationTestClient struct{}

// Publish is unused by the translation worker.
func (translationTestClient) Publish(context.Context, string, any) error { return nil }

// Request returns a supported source language or one generated target value.
func (translationTestClient) Request(_ context.Context, subject string, _ any, response any) error {
	switch subject {
	case "moments.translate.rpc.detect":
		return json.Unmarshal([]byte(`{"language":"en"}`), response)
	case "moments.translate.rpc.translate":
		return json.Unmarshal([]byte(`{"value":"translated","model":"Helsinki-NLP/opus-mt"}`), response)
	default:
		return errors.New("unexpected model subject")
	}
}

// Drain completes the no-op test transport lifecycle.
func (translationTestClient) Drain() error { return nil }

// Close completes the no-op test transport lifecycle.
func (translationTestClient) Close() {}

// captionDirectionClient records caption translation directions without loading ONNX.
type captionDirectionClient struct {
	translationTestClient
	directions []string
}

// Request captures caption calls while preserving the standard fixture replies.
func (c *captionDirectionClient) Request(ctx context.Context, subject string, request, response any) error {
	if subject == "moments.translate.rpc.translate" {
		input := request.(struct {
			Text   string `json:"text"`
			Source string `json:"source"`
			Target string `json:"target"`
		})
		if strings.HasPrefix(input.Text, "A ") {
			c.directions = append(c.directions, input.Target)
		}
	}
	return c.translationTestClient.Request(ctx, subject, request, response)
}

// mustCaptionTranslationStore prepares one gallery with an English caption and a Ukrainian model result.
func mustCaptionTranslationStore(t *testing.T) *galleryStore {
	t.Helper()
	store, err := openGalleryStore(filepath.Join(t.TempDir(), "moments.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.close() })
	for _, statement := range []string{
		`INSERT INTO galleries(id,type,name,description,owner_id,visibility,created_at,updated_at) VALUES('gallery','COLLECTION','Cats','','owner','PUBLIC','now','now')`,
		`INSERT INTO media_files(path,media_type) VALUES('/cats.jpg','IMAGE')`,
		`INSERT INTO gallery_media(gallery_id,path,media_type) VALUES('gallery','/cats.jpg','IMAGE')`,
		`INSERT INTO media_captions(path,caption,search_key,model,updated_at) VALUES('/cats.jpg','A small cat','a small cat','HuggingFaceTB/SmolVLM-256M-Instruct','now')`,
	} {
		if _, err := store.db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.db.Exec(`INSERT INTO media_caption_translations(path,language,caption,search_key,source_hash,updated_at) VALUES('/cats.jpg','uk','Маленький кіт','маленький кіт',?,'now')`, translationHash("A small cat")); err != nil {
		t.Fatal(err)
	}
	return store
}

// TestUkrainianCaptionSearch expects a Ukrainian query to find and display its saved translation.
func TestUkrainianCaptionSearch(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	controller := galleryController{store: store, auth: authStub{session: browserauth.Session{UserID: "owner"}}}
	output, err := controller.list(context.Background(), &listGalleryInput{Lang: "uk", Q: "кіт", DisableE5Vectors: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Body.MatchingMedia.Items) != 1 || output.Body.MatchingMedia.Items[0].Caption == nil || *output.Body.MatchingMedia.Items[0].Caption != "Маленький кіт" {
		t.Fatalf("Ukrainian caption search = %+v", output.Body.MatchingMedia.Items)
	}
}

// TestMediaResultsLocalizesCaption keeps an open album's caption in the selected UI language.
func TestMediaResultsLocalizesCaption(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	controller := galleryController{store: store, auth: authStub{session: browserauth.Session{UserID: "owner"}}}
	output, err := controller.mediaResults(t.Context(), &mediaResultsInput{ID: "gallery", Lang: "uk"})
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Body.Items) != 1 || output.Body.Items[0].Caption == nil || *output.Body.Items[0].Caption != "Маленький кіт" {
		t.Fatalf("localized media caption = %+v", output.Body.Items)
	}
}

// TestMediaSearchLocalizesGalleryLinks expects photo matches to show translated gallery names.
func TestMediaSearchLocalizesGalleryLinks(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	if _, err := store.db.Exec(`INSERT INTO gallery_text_translations(gallery_id,field,language,value,origin,source_hash,updated_at) VALUES('gallery','name','uk','Коти','MANUAL',?,'now')`, translationHash("Cats")); err != nil {
		t.Fatal(err)
	}
	controller := galleryController{store: store, auth: authStub{session: browserauth.Session{UserID: "owner"}}}
	output, err := controller.list(context.Background(), &listGalleryInput{Lang: "uk", Q: "кіт", DisableE5Vectors: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(output.Body.MatchingMedia.Items) != 1 || len(output.Body.MatchingMedia.Items[0].LinkedGalleries) != 1 || output.Body.MatchingMedia.Items[0].LinkedGalleries[0].Name != "Коти" {
		t.Fatalf("localized media gallery links = %+v", output.Body.MatchingMedia.Items)
	}
}

// TestCaptionChangeInvalidatesTranslations expects a fresh caption to remove stale model text.
func TestCaptionChangeInvalidatesTranslations(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	if _, err := store.db.Exec(`UPDATE media_captions SET caption='A larger cat' WHERE path='/cats.jpg'`); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := store.db.QueryRow(`SELECT count(*) FROM media_caption_translations WHERE path='/cats.jpg'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("stale caption translations = %d", count)
	}
}

// TestSemanticPhotoCandidatesKeepTranslatedMatches expects Ukrainian caption text to count as lexical evidence.
func TestSemanticPhotoCandidatesKeepTranslatedMatches(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	controller := galleryController{store: store}
	candidates, err := controller.semanticCandidates(context.Background(), "owner", &listGalleryInput{Q: "кіт"})
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || !candidates[0].lexical {
		t.Fatalf("semantic photo candidates = %+v", candidates)
	}
}

// TestSemanticGalleryCandidatesKeepTranslatedMatches expects Ukrainian names to count as lexical evidence.
func TestSemanticGalleryCandidatesKeepTranslatedMatches(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	if _, err := store.db.Exec(`INSERT INTO gallery_text_translations(gallery_id,field,language,value,origin,source_hash,updated_at) VALUES('gallery','name','uk','Коти','MANUAL',?,'now')`, translationHash("Cats")); err != nil {
		t.Fatal(err)
	}
	controller := galleryController{store: store}
	candidates, err := controller.gallerySemanticCandidates(context.Background(), "owner", &listGalleryInput{Q: "коти"})
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) != 1 || !candidates[0].lexical {
		t.Fatalf("semantic gallery candidates = %+v", candidates)
	}
}

// TestAutomaticPassQueuesNewCaptionTranslation expects the timer callback to enqueue a gallery translation job.
func TestAutomaticPassQueuesNewCaptionTranslation(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	manager := newScanManager(store, nil, fileServiceClient{}, &cityIndex{messaging: translationTestClient{}})
	manager.automaticTranslations = true
	if err := manager.processAutomaticSearch(t.Context()); err != nil {
		t.Fatal(err)
	}
	var pending int
	if err := store.db.QueryRow(`SELECT count(*) FROM translation_scan_jobs WHERE gallery_id='gallery' AND status='PENDING'`).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Fatalf("pending translation jobs = %d", pending)
	}
}

// TestTranslationWorkerIncludesNewCaption expects one queued pass to process a new caption.
func TestTranslationWorkerIncludesNewCaption(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	if _, err := store.db.Exec(`UPDATE media_captions SET caption='A new cat' WHERE path='/cats.jpg'`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO gallery_user_tags(id,gallery_id,value,normalized_key,created_at,updated_at) VALUES('tag','gallery','summer','summer','now','now')`); err != nil {
		t.Fatal(err)
	}
	manager := newScanManager(store, nil, fileServiceClient{}, &cityIndex{messaging: translationTestClient{}})
	mustRunGalleryTranslation(t, manager, false)
	var count int
	if err := store.db.QueryRow(`SELECT count(*) FROM media_caption_translations WHERE path='/cats.jpg'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("new caption translations = %d", count)
	}
}

// TestTranslationWorkerGroupsCaptionDirections makes adjacent captions reuse each loaded direction.
func TestTranslationWorkerGroupsCaptionDirections(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	mustSearchRows(t, store,
		`INSERT INTO media_files(path,media_type) VALUES('/dog.jpg','IMAGE')`,
		`INSERT INTO gallery_media(gallery_id,path,media_type) VALUES('gallery','/dog.jpg','IMAGE')`,
		`INSERT INTO media_captions(path,caption,search_key,model,updated_at) VALUES('/dog.jpg','A dog','a dog','test','now')`,
	)
	client := &captionDirectionClient{}
	manager := newScanManager(store, nil, fileServiceClient{}, &cityIndex{messaging: client})
	mustRunGalleryTranslation(t, manager, true)
	if got := strings.Join(client.directions, ","); got != "uk,uk,da,da" {
		t.Fatalf("caption directions = %s, want uk,uk,da,da", got)
	}
}

// mustRunGalleryTranslation executes a queued fixture job without starting the dispatcher.
func mustRunGalleryTranslation(t *testing.T, manager *scanManager, force bool) {
	t.Helper()
	job, err := manager.startTranslation("gallery", "owner", "service", force)
	if err != nil {
		t.Fatal(err)
	}
	manager.seats <- struct{}{}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	manager.runTranslationScan(ctx, job, "owner")
}
