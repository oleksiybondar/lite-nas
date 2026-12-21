package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	contract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/messaging"
	"lite-nas/shared/testutil/authtokentest"
	"lite-nas/shared/testutil/messagingtest"
)

func TestAIMetadataCleanupCancelsAndDrainsModelScans(t *testing.T) {
	store, _ := mustSearchFixture(t)
	settings := &applicationSettings{}
	settings.aiStartRequested.Store(true)
	cancelled := make(chan struct{})
	manager := &scanManager{
		store:  store,
		places: &cityIndex{settings: settings},
		active: map[string]*activeScan{
			"gallery": {jobID: "active", kind: "CAPTION", cancel: func() { close(cancelled) }},
		},
		queue: []queuedTask{{job: scanJob{ID: "queued", Kind: "VECTOR"}}},
	}
	result := make(chan error, 1)
	go func() {
		_, err := manager.cleanAIMetadata(t.Context())
		result <- err
	}()
	<-cancelled
	select {
	case err := <-result:
		t.Fatalf("cleanup returned before the active scan drained: %v", err)
	default:
	}
	manager.mu.Lock()
	if len(manager.queue) != 0 {
		t.Errorf("queued AI tasks = %d, want none", len(manager.queue))
	}
	delete(manager.active, "gallery")
	manager.mu.Unlock()
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if settings.aiStartRequested.Load() {
		t.Fatal("cleanup left AI processing enabled")
	}
}

// TestCleanAIMetadataDeletesGeneratedAndPreservesManualRecords covers model-owned data only.
func TestCleanAIMetadataDeletesGeneratedAndPreservesManualRecords(t *testing.T) {
	store, router := mustSearchFixture(t)
	galleryID := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
	mustSearchRows(t, store,
		`INSERT INTO media_files(path,media_type) VALUES('/home/alice/photo.jpg','IMAGE')`,
		`INSERT INTO gallery_media(gallery_id,path,media_type) VALUES('`+galleryID+`','/home/alice/photo.jpg','IMAGE')`,
		`INSERT INTO media_captions(path,caption,search_key,model,updated_at) VALUES('/home/alice/photo.jpg','A photo','a photo','model','now')`,
		`INSERT INTO media_caption_translations(path,language,caption,search_key,source_hash,updated_at) VALUES('/home/alice/photo.jpg','uk','Фото','фото','hash','now')`,
		`INSERT INTO media_embeddings(path,model,text_hash,vector) VALUES('/home/alice/photo.jpg','e5','hash',x'01')`,
		`INSERT INTO gallery_embeddings(gallery_id,model,text_hash,vector) VALUES('`+galleryID+`','e5','hash',x'01')`,
		`INSERT INTO gallery_text_translations(gallery_id,field,language,value,origin,source_hash,updated_at) VALUES
			('`+galleryID+`','name','uk','Модель','MODEL','hash','now'),
			('`+galleryID+`','name','da','Manuel','MANUAL','hash','now')`,
		`INSERT INTO gallery_user_tags(id,gallery_id,value,normalized_key,created_at,updated_at) VALUES('user-tag','`+galleryID+`','Family','family','now','now')`,
		`INSERT INTO gallery_user_tag_translations(tag_id,language,value,origin,source_hash,updated_at) VALUES
			('user-tag','uk','Модель','MODEL','hash','now'),
			('user-tag','da','Manuel','MANUAL','hash','now')`,
		`INSERT INTO scan_batches(id,gallery_id,requested_by,created_at,expires_at,status)
			VALUES('ai-cleanup-batch','`+galleryID+`','alice','now','later','READY')`,
		`INSERT INTO scan_batch_steps(batch_id,position,kind,force,status)
			VALUES('ai-cleanup-batch',1,'CAPTION',0,'PLANNED')`,
	)

	response, err := cleanAIMetadata(t.Context(), store.db)
	if err != nil {
		t.Fatal(err)
	}
	if response.Deleted != 6 {
		t.Fatalf("deleted record count = %d, want 6", response.Deleted)
	}
	var generated, manual int
	err = store.db.QueryRow(`SELECT
		(SELECT count(*) FROM media_captions) +
		(SELECT count(*) FROM media_caption_translations) +
		(SELECT count(*) FROM media_embeddings) +
		(SELECT count(*) FROM gallery_embeddings) +
		(SELECT count(*) FROM gallery_text_translations WHERE origin='MODEL') +
		(SELECT count(*) FROM gallery_user_tag_translations WHERE origin='MODEL'),
		(SELECT count(*) FROM gallery_text_translations WHERE origin='MANUAL') +
		(SELECT count(*) FROM gallery_user_tag_translations WHERE origin='MANUAL')`).Scan(&generated, &manual)
	if err != nil {
		t.Fatal(err)
	}
	if generated != 0 || manual != 2 {
		t.Fatalf("generated records = %d, manual records = %d, want 0 and 2", generated, manual)
	}
	var batchStep string
	if err := store.db.QueryRow(`SELECT status FROM scan_batch_steps WHERE batch_id='ai-cleanup-batch'`).Scan(&batchStep); err != nil {
		t.Fatal(err)
	}
	if batchStep != "CANCELLED" {
		t.Fatalf("pending AI batch step = %q, want CANCELLED", batchStep)
	}
}

// TestAIMetadataCleanupRPCRequiresAdministrator protects the internal destructive RPC.
func TestAIMetadataCleanupRPCRequiresAdministrator(t *testing.T) {
	_, settings, client, _ := mustSettingsRouter(t, []string{"user"})
	verifier, token := authtokentest.MustIssueAccessToken(t, []string{"user"})
	manager := &scanManager{store: &galleryStore{db: settings.db}}
	server := &messagingtest.RecordingServer{}
	if err := manager.registerAIMetadataCleanupRPC(server, client, verifier); err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(contract.AIMetadataCleanupRequest{AccessToken: token})
	if err != nil {
		t.Fatal(err)
	}
	_, err = server.Handlers[contract.AIMetadataCleanupRPCSubject](t.Context(), messaging.Envelope{Payload: payload})
	if err == nil {
		t.Fatal("non-administrator cleanup request was accepted")
	}
}

// TestAIMetadataCleanupHTTPCallsRPC wires the administrator endpoint to the shared RPC contract.
func TestAIMetadataCleanupHTTPCallsRPC(t *testing.T) {
	router, _, client, token := mustSettingsRouter(t, []string{"admin"})
	request := httptest.NewRequest(http.MethodPost, "/api/ai-metadata/cleanup", strings.NewReader("{}"))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if client.cleanupCalls != 1 {
		t.Fatalf("cleanup RPC calls = %d, want 1", client.cleanupCalls)
	}
	var result contract.AIMetadataCleanupResponse
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Deleted != 3 {
		t.Fatalf("deleted records = %d, want 3", result.Deleted)
	}
}

// TestAIMetadataCleanupHTTPEndpointRejectsNonAdministrators checks the browser boundary.
func TestAIMetadataCleanupHTTPEndpointRejectsNonAdministrators(t *testing.T) {
	router, _, client, token := mustSettingsRouter(t, []string{"user"})
	request := httptest.NewRequest(http.MethodPost, "/api/ai-metadata/cleanup", strings.NewReader("{}"))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want forbidden", response.Code)
	}
	if client.cleanupCalls != 0 {
		t.Fatalf("cleanup RPC calls = %d, want none", client.cleanupCalls)
	}
}
