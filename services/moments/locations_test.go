package main

import (
	"net/http"
	"net/url"
	"path/filepath"
	"reflect"
	"testing"

	"lite-nas/shared/browserauth"
)

// TestListLocations checks folded prefixes, stable pages, and gallery visibility.
func TestListLocations(t *testing.T) {
	store, err := openGalleryStore(filepath.Join(t.TempDir(), "moments.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.close() })
	router := newRouterWithStore(authStub{session: browserauth.Session{UserID: "alice"}}, "", store)
	id := mustNamedGallery(t, router, "COLLECTION", "Trip", "")
	for _, place := range []struct{ id, value, key string }{
		{"one", "Málaga, Spain", "malaga, spain"},
		{"two", "Madrid, Spain", "madrid, spain"},
		{"three", "Copenhagen, Denmark", "copenhagen, denmark"},
	} {
		path := "/home/alice/" + place.id + ".jpg"
		if _, err := store.db.Exec(`INSERT INTO gallery_media(gallery_id,path,media_type) VALUES(?,?,'IMAGE')`, id, path); err != nil {
			t.Fatal(err)
		}
		if _, err := store.db.Exec(`INSERT INTO media_files(path,media_type) VALUES(?,'IMAGE')`, path); err != nil {
			t.Fatal(err)
		}
		if _, err := store.db.Exec(`INSERT INTO tags(id,category,value,normalized_key,search_key) VALUES(?,'LOCATION',?,?,?)`, place.id, place.value, place.key, place.key); err != nil {
			t.Fatal(err)
		}
		if _, err := store.db.Exec(`INSERT INTO media_file_tags(path,tag_id) VALUES(?,?)`, path, place.id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.db.Exec(`INSERT INTO galleries(id,type,name,owner_id,visibility,created_at,updated_at) VALUES('private','COLLECTION','Private','bob','PRIVATE','2026-01-01','2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO gallery_media(gallery_id,path,media_type) VALUES('private','/home/bob/photo.jpg','IMAGE')`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO media_files(path,media_type) VALUES('/home/bob/photo.jpg','IMAGE')`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO tags(id,category,value,normalized_key,search_key) VALUES('hidden','LOCATION','Malta','malta','malta')`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO media_file_tags(path,tag_id) VALUES('/home/bob/photo.jpg','hidden')`); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, query string
		want        []string
		hasMore     bool
	}{
		{"folded prefix", "prefix=" + url.QueryEscape("Mála"), []string{"Málaga, Spain"}, false},
		{"first page", "prefix=ma&limit=1", []string{"Madrid, Spain"}, true},
		{"next page", "prefix=ma&limit=1&offset=1", []string{"Málaga, Spain"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := mustGalleryRequest(t, router, http.MethodGet, "/api/locations?"+test.query, "", http.StatusOK)
			page := mustGalleryJSON[struct {
				Items   []string `json:"items"`
				HasMore bool     `json:"hasMore"`
			}](t, body)
			if !reflect.DeepEqual(page.Items, test.want) || page.HasMore != test.hasMore {
				t.Fatalf("locations = %+v, want %v hasMore=%v", page, test.want, test.hasMore)
			}
		})
	}
}

// TestListLocationsRejectsInvalidPage checks the Huma query boundary.
func TestListLocationsRejectsInvalidPage(t *testing.T) {
	router := mustGalleryRouter(t, "alice")
	mustGalleryRequest(t, router, http.MethodGet, "/api/locations?limit=101", "", http.StatusUnprocessableEntity)
}
