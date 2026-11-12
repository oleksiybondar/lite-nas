package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"lite-nas/shared/browserauth"
)

// mustActiveScansFixture creates two live jobs owned by different users.
func mustActiveScansFixture(t *testing.T) (http.Handler, *scanManager) {
	t.Helper()
	store, err := openGalleryStore(filepath.Join(t.TempDir(), "moments.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.close() })
	for _, row := range []struct{ id, owner, job string }{{"g1", "alice", "j1"}, {"g2", "bob", "j2"}} {
		if _, err := store.db.Exec(`INSERT INTO galleries(id,type,name,owner_id,visibility,created_at,updated_at) VALUES(?,'COLLECTION',? ,?,'PRIVATE','now','now')`, row.id, row.id, row.owner); err != nil {
			t.Fatal(err)
		}
		if _, err := store.db.Exec(`INSERT INTO media_scan_jobs(id,gallery_id,requested_by,kind,status,created_at) VALUES(?,?,?,'MEDIA','RUNNING','now')`, row.job, row.id, row.owner); err != nil {
			t.Fatal(err)
		}
	}
	auth := authStub{session: browserauth.Session{UserID: "alice"}}
	scans := newScanManager(store, auth, fileServiceClient{})
	scans.active["g1"] = &activeScan{jobID: "j1", kind: "MEDIA", token: "old"}
	scans.active["g2"] = &activeScan{jobID: "j2", kind: "MEDIA", token: "old"}
	return newRouterWithScanManager(auth, "", store, fileServiceClient{}, "", "/home", nil, scans), scans
}

// TestActiveScansListsOnlyOwnedGallery verifies user-wide status does not expose other owners.
func TestActiveScansListsOnlyOwnedGallery(t *testing.T) {
	router, _ := mustActiveScansFixture(t)
	request := httptest.NewRequest(http.MethodGet, "/api/scans/active", nil)
	request.Header.Set("Authorization", "Bearer current")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	var body struct {
		Items []activeScanInfo `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 1 || body.Items[0].Scan.GalleryID != "g1" {
		t.Fatalf("active jobs = %+v", body.Items)
	}
}

// TestActiveScansRenewsManualToken keeps a closed editor's manual scan authorized.
func TestActiveScansRenewsManualToken(t *testing.T) {
	router, scans := mustActiveScansFixture(t)
	request := httptest.NewRequest(http.MethodGet, "/api/scans/active", nil)
	request.Header.Set("Authorization", "Bearer current")
	router.ServeHTTP(httptest.NewRecorder(), request)
	if scans.currentToken("g1", "j1") != "current" {
		t.Fatal("manual scan token was not renewed")
	}
}
