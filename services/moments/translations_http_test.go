package main

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
)

// TestManualGalleryTranslationIsSelected prepares a gallery, saves Ukrainian text,
// and expects the localized read to retain the original alongside its translation.
func TestManualGalleryTranslationIsSelected(t *testing.T) {
	router := mustGalleryRouter(t, "owner")
	id := mustCreateCollection(t, router)
	mustGalleryRequest(t, router, http.MethodPut, "/api/galleries/"+id+"/translations/uk", `{"name":"Збережене"}`, http.StatusOK)
	body := mustGalleryRequest(t, router, http.MethodGet, "/api/galleries/"+id+"?lang=uk", "", http.StatusOK)
	var gallery struct {
		Name         string `json:"name"`
		OriginalName string `json:"originalName"`
	}
	if err := json.Unmarshal(body, &gallery); err != nil {
		t.Fatal(err)
	}
	if gallery.Name != "Збережене" || gallery.OriginalName != "Saved" {
		t.Fatalf("localized gallery = %+v", gallery)
	}
}

// TestManualGalleryTranslationAppearsInList saves Ukrainian text and expects
// the paged feed to return it when the caller selects Ukrainian.
func TestManualGalleryTranslationAppearsInList(t *testing.T) {
	router := mustGalleryRouter(t, "owner")
	id := mustCreateCollection(t, router)
	mustGalleryRequest(t, router, http.MethodPut, "/api/galleries/"+id+"/translations/uk", `{"name":"Збережене"}`, http.StatusOK)
	body := mustGalleryRequest(t, router, http.MethodGet, "/api/galleries?lang=uk", "", http.StatusOK)
	var list struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].Name != "Збережене" {
		t.Fatalf("localized gallery list = %+v", list.Items)
	}
}

// TestForceTranslationPreservesManualValue prepares a corrected target,
// requests a forced pass, and expects the human text to remain intact.
func TestForceTranslationPreservesManualValue(t *testing.T) {
	store, err := openGalleryStore(filepath.Join(t.TempDir(), "moments.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.close() })
	_, err = store.db.Exec(`INSERT INTO galleries(id,type,name,owner_id,visibility,created_at,updated_at) VALUES('gallery','COLLECTION','Saved','owner','PUBLIC','now','now')`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.db.Exec(`INSERT INTO gallery_text_translations(gallery_id,field,language,value,origin,source_hash,updated_at) VALUES('gallery','name','uk','Власний текст','MANUAL',?,'now'),('gallery','name','da','Egen tekst','MANUAL',?,'now')`, translationHash("Saved"), translationHash("Saved"))
	if err != nil {
		t.Fatal(err)
	}
	manager := scanManager{store: store}
	if err := manager.translateSource(context.Background(), "gallery_text_translations", "gallery_id", "gallery", "name", "Saved", "en", true); err != nil {
		t.Fatal(err)
	}
	var value string
	if err := store.db.QueryRow(`SELECT value FROM gallery_text_translations WHERE gallery_id='gallery' AND language='uk'`).Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "Власний текст" {
		t.Fatalf("manual translation = %q", value)
	}
}
