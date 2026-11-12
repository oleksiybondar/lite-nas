package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	authcontract "lite-nas/shared/contracts/auth"
	"lite-nas/shared/servicetoken"
)

// serviceTokenReply returns one controlled Moments identity for worker tests.
type serviceTokenReply struct{}

// Request implements the service token RPC used by the automatic media worker.
func (serviceTokenReply) Request(_ context.Context, subject string, _ any, response any) error {
	if subject != authcontract.ServiceTokenLoginRPCSubject {
		return errors.New("unexpected service token RPC")
	}
	*response.(*authcontract.ServiceTokenLoginResponse) = authcontract.ServiceTokenLoginResponse{
		AccessToken: "system-token", RefreshToken: "refresh-token", ExpiresAt: time.Now().Add(time.Hour),
	}
	return nil
}

// TestAutomaticMediaScansAllOwners verifies the idle pass uses the Moments system identity.
func TestAutomaticMediaScansAllOwners(t *testing.T) {
	store, err := openGalleryStore(filepath.Join(t.TempDir(), "moments.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.close() })
	if _, err := store.db.Exec(`INSERT INTO galleries(id,type,name,owner_id,visibility,upload_directory,created_at,updated_at) VALUES('gallery','ALBUM','Photos','alice','PRIVATE','/home/alice/photos','now','now')`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(`INSERT INTO galleries(id,type,name,owner_id,visibility,upload_directory,created_at,updated_at) VALUES('gallery2','ALBUM','Other photos','bob','PRIVATE','/home/alice/photos','now','now')`); err != nil {
		t.Fatal(err)
	}
	files := fileServiceClient{origin: "http://127.0.0.1:8082", client: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Header.Get("Authorization") != "Bearer system-token" {
			return &http.Response{StatusCode: http.StatusForbidden, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		body := `[{"path":"/home/alice/photos/photo.jpg","kind":"file"}]`
		if strings.HasPrefix(request.URL.Path, "/metadata/") {
			body = `{"path":"/home/alice/photos/photo.jpg","mediaType":"IMAGE","contentType":"image/jpeg","tags":[]}`
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	manager := newScanManager(store, nil, files)
	manager.automaticMedia = true
	manager.tokens, err = servicetoken.NewManager(serviceTokenReply{}, servicetoken.Options{Service: "lite-nas-moments"})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.processAutomaticSearch(t.Context()); err != nil {
		t.Fatal(err)
	}
	var completed int
	if err := store.db.QueryRow(`SELECT COUNT(*) FROM media_scan_jobs WHERE kind='MEDIA' AND status='COMPLETED'`).Scan(&completed); err != nil {
		t.Fatal(err)
	}
	if completed != 2 {
		t.Fatalf("completed automatic scans = %d, want 2", completed)
	}
}
