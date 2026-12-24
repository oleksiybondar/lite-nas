package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"lite-nas/shared/browserauth"
)

// searchVectorClient returns a deterministic E5 query vector over the worker boundary.
type searchVectorClient struct{}

func (searchVectorClient) Publish(context.Context, string, any) error { return nil }
func (searchVectorClient) Drain() error                               { return nil }
func (searchVectorClient) Close()                                     {}
func (searchVectorClient) Request(_ context.Context, _ string, _ any, response any) error {
	vector := make([]float32, 384)
	vector[0] = 1
	response.(*embeddingReply).Vectors = []string{base64.StdEncoding.EncodeToString(encodeVector(vector))}
	return nil
}

// TestLiteralSearchWordThreshold verifies each requested query-length tier.
func TestLiteralSearchWordThreshold(t *testing.T) {
	for _, test := range []struct {
		name, query, text string
		want              bool
	}{
		{"one word", "cat", "a cat", true},
		{"two words need one", "cat dog", "cat", true},
		{"three words need two", "cat dog tree", "cat", false},
		{"five words need two", "cat dog tree red sky", "dog tree", true},
		{"six words need four", "cat dog tree red sky sun", "cat dog tree", false},
		{"eight words need four", "cat dog tree red sky sun sea rain", "cat dog tree red", true},
		{"nine words need five", "cat dog tree red sky sun sea rain wind", "cat dog tree red", false},
		{"unicode normalization", "КОШЕНЯ", "кошеня", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := matchesLiteralSearch(test.text, test.query); got != test.want {
				t.Fatalf("matchesLiteralSearch(%q, %q) = %t", test.text, test.query, got)
			}
		})
	}
}

// TestSemanticModeSkipsMissingVectorsAndAppliesThreshold keeps valid E5 matches available.
func TestSemanticModeSkipsMissingVectorsAndAppliesThreshold(t *testing.T) {
	store, router := mustSearchFixture(t)
	want := mustNamedGallery(t, router, "COLLECTION", "Strong", "")
	_ = mustNamedGallery(t, router, "COLLECTION", "Weak", "")
	_ = mustNamedGallery(t, router, "COLLECTION", "Missing", "")
	controller := galleryController{store: store}
	input := &listGalleryInput{Q: "кіт", SearchMode: "semantic"}
	candidates, err := controller.gallerySemanticCandidates(t.Context(), "alice", input)
	if err != nil {
		t.Fatal(err)
	}
	query := make([]float32, 384)
	query[0] = 1
	for _, candidate := range candidates {
		if strings.Contains(candidate.text, "Missing") {
			continue
		}
		vector := make([]float32, 384)
		if candidate.id == want {
			vector[0] = 1
		} else {
			vector[1] = 1
		}
		if err := store.saveScanEmbedding(t.Context(), true, candidate.id, e5Model, candidate.hash, 384, vector); err != nil {
			t.Fatal(err)
		}
	}
	controller.scans = &scanManager{places: &cityIndex{
		embeddingModel: "e5", embeddingScript: "/model", embeddingWorker: &embeddingWorker{rpc: translationTestClient{}},
	}}
	ids, err := controller.semanticGalleryIDs(t.Context(), "alice", input, &query)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != want || !input.semanticIncomplete {
		t.Fatalf("semantic ids = %v, incomplete = %t", ids, input.semanticIncomplete)
	}
}

// TestSearchCalibrationIsAdministratorOnly checks the saved global setting's boundary.
func TestSearchCalibrationIsAdministratorOnly(t *testing.T) {
	router, _, _, token := mustSettingsRouter(t, []string{"user"})
	request := httptest.NewRequest(http.MethodPut, "/api/search-calibration", strings.NewReader(`{"threshold":0.8}`))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", response.Code)
	}
}

// TestSearchPreviewRequiresAdministrator prevents overriding the global threshold for ordinary users.
func TestSearchPreviewRequiresAdministrator(t *testing.T) {
	_, router := mustSearchFixture(t)
	mustGalleryRequest(t, router, http.MethodGet, "/api/galleries?searchMode=semantic&q=cat&searchThreshold=0", "", http.StatusForbidden)
}

// TestSearchCalibrationDefaultsToProvisional verifies the initial administrator-facing value.
func TestSearchCalibrationDefaultsToProvisional(t *testing.T) {
	router, _, _, token := mustSettingsRouter(t, []string{"admin"})
	request := httptest.NewRequest(http.MethodGet, "/api/search-calibration", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatal(response.Body.String())
	}
	var result searchCalibration
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Threshold != 0.75 || result.Calibrated || result.Model != "e5" {
		t.Fatalf("initial calibration = %+v", result)
	}
}

// TestGallerySearchSkipsModelInferenceDuringBackgroundWork preserves lexical search under load.
func TestGallerySearchSkipsModelInferenceDuringBackgroundWork(t *testing.T) {
	store, _ := mustSearchFixture(t)
	auth := authStub{session: browserauth.Session{UserID: "alice"}}
	_, settings, _, _ := mustSettingsRouter(t, []string{"user"})
	settings.modes.Store("ai.translate", "local")
	client := &modelTestClient{}
	manager := newScanManager(store, auth, fileServiceClient{}, &cityIndex{settings: settings, messaging: client})
	manager.active["busy-gallery"] = &activeScan{kind: "CAPTION"}
	router := newRouterWithScanManager(auth, "", store, fileServiceClient{}, "", "", nil, manager)

	mustGalleryRequest(t, router, http.MethodGet,
		"/api/galleries?q="+url.QueryEscape("Кіт")+"&disableE5Vectors=true", "", http.StatusOK)
	if len(client.subjects) != 0 {
		t.Fatalf("model RPCs during active background work = %v", client.subjects)
	}
}

// TestSearchCalibrationPersists verifies the saved threshold is used by search.
func TestSearchCalibrationPersists(t *testing.T) {
	router, settings, _, token := mustSettingsRouter(t, []string{"admin"})
	request := httptest.NewRequest(http.MethodPut, "/api/search-calibration", strings.NewReader(`{"threshold":0.82}`))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatal(response.Body.String())
	}
	var result searchCalibration
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	controller := galleryController{store: &galleryStore{db: settings.db}}
	threshold, err := controller.semanticThreshold(context.Background(), &listGalleryInput{SearchMode: "semantic"}, "e5")
	if err != nil {
		t.Fatal(err)
	}
	if threshold != 0.82 || !result.Calibrated {
		t.Fatalf("threshold = %v, calibrated = %t", threshold, result.Calibrated)
	}
}

// TestLiteralSearchMatchesSavedCaptionTranslation finds a translation independently of the UI language.
func TestLiteralSearchMatchesSavedCaptionTranslation(t *testing.T) {
	store := mustCaptionTranslationStore(t)
	router := newRouterWithStore(authStub{session: browserauth.Session{UserID: "owner"}}, "", store)
	body := mustGalleryRequest(t, router, http.MethodGet, "/api/galleries?searchMode=literal&q="+url.QueryEscape("КІТ")+"&lang=en", "", http.StatusOK)
	page := mustGalleryJSON[struct {
		MatchingMedia struct {
			Total int `json:"total"`
		} `json:"matchingMedia"`
	}](t, body)
	if page.MatchingMedia.Total != 1 {
		t.Fatalf("matching translated captions = %d", page.MatchingMedia.Total)
	}
}

// TestLiteralSearchCombinesPhotoFields counts words across the same photo's caption and tags.
func TestLiteralSearchCombinesPhotoFields(t *testing.T) {
	store, router := mustSearchFixture(t)
	id := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
	mustSearchRows(t, store,
		`INSERT INTO media_files(path,media_type) VALUES('/home/alice/photo.jpg','IMAGE')`,
		`INSERT INTO gallery_media(gallery_id,path,media_type) VALUES('`+id+`','/home/alice/photo.jpg','IMAGE')`,
		`INSERT INTO media_captions(path,caption,search_key,model,updated_at) VALUES('/home/alice/photo.jpg','Blue sky','blue sky','test','now')`,
		`INSERT INTO media_person_tags(id,path,value,normalized_key,search_key,created_at) VALUES('person','/home/alice/photo.jpg','Alice','alice','alice','now')`,
	)
	body := mustGalleryRequest(t, router, http.MethodGet, "/api/galleries?searchMode=literal&q="+url.QueryEscape("blue Alice ocean"), "", http.StatusOK)
	page := mustGalleryJSON[struct {
		MatchingMedia struct {
			Total int `json:"total"`
		} `json:"matchingMedia"`
	}](t, body)
	if page.MatchingMedia.Total != 1 {
		t.Fatalf("cross-field photo matches = %d", page.MatchingMedia.Total)
	}
}

// TestSemanticModeExcludesLiteralMatches keeps the two independently paged result sets disjoint.
func TestSemanticModeExcludesLiteralMatches(t *testing.T) {
	store, router := mustSearchFixture(t)
	mustNamedGallery(t, router, "COLLECTION", "Tree", "")
	want := mustNamedGallery(t, router, "COLLECTION", "Forest", "")
	controller := galleryController{store: store}
	candidates, err := controller.gallerySemanticCandidates(t.Context(), "alice", &listGalleryInput{})
	if err != nil {
		t.Fatal(err)
	}
	vector := make([]float32, 384)
	vector[0] = 1
	for _, candidate := range candidates {
		if err := store.saveScanEmbedding(t.Context(), true, candidate.id, e5Model, candidate.hash, 384, vector); err != nil {
			t.Fatal(err)
		}
	}
	auth := authStub{session: browserauth.Session{UserID: "alice"}}
	places := &cityIndex{embeddingModel: "e5", embeddingScript: "/model", embeddingWorker: &embeddingWorker{rpc: searchVectorClient{}}}
	scans := newScanManager(store, auth, fileServiceClient{}, places)
	router = newRouterWithScanManager(auth, "", store, fileServiceClient{}, "", "", nil, scans)
	for _, test := range []struct {
		name, category string
		want           []string
	}{
		{"default results", "", []string{want}},
		{"gallery results", "&resultCategory=gallery", []string{want}},
		{"photo results omit galleries", "&resultCategory=photo", []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := mustGalleryRequest(t, router, http.MethodGet, "/api/galleries?searchMode=semantic&q=tree"+test.category, "", http.StatusOK)
			result := mustGalleryJSON[struct {
				Items []struct {
					ID string `json:"id"`
				} `json:"items"`
			}](t, body)
			ids := make([]string, 0, len(result.Items))
			for _, item := range result.Items {
				ids = append(ids, item.ID)
			}
			if !slices.Equal(ids, test.want) {
				t.Fatalf("semantic gallery results = %v, want %v", ids, test.want)
			}
		})
	}
}
