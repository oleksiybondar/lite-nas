package main

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"lite-nas/shared/browserauth"
)

const albumActionPhoto = "/photos/trip/bob/photo.jpg"

type albumFileTransport func(*http.Request) (*http.Response, error)

func (transport albumFileTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

func mustAlbumActionController(t *testing.T, user string, owner bool) (galleryController, string, *[]string) {
	t.Helper()
	store, _ := mustSearchFixture(t)
	const id = "00000000-0000-4000-8000-000000000001"
	mustSearchRows(t, store,
		`INSERT INTO galleries(id,type,name,owner_id,visibility,upload_directory,created_at,updated_at)
		 VALUES('`+id+`','ALBUM','Trip','alice','PUBLIC','/photos/trip','now','now')`,
		`INSERT INTO media_files(path,media_type) VALUES('`+albumActionPhoto+`','IMAGE')`,
		`INSERT INTO gallery_media(gallery_id,path,media_type) VALUES('`+id+`','`+albumActionPhoto+`','IMAGE')`)
	var calls []string
	files := fileServiceClient{origin: "http://files.example", client: &http.Client{Transport: albumFileTransport(func(req *http.Request) (*http.Response, error) {
		calls = append(calls, req.Method+" "+req.URL.RequestURI())
		if req.Method == http.MethodDelete {
			return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		if strings.HasPrefix(req.URL.Path, "/metadata/") {
			body := `{"path":"` + albumActionPhoto + `","mediaType":"IMAGE"}`
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
		isOwned := "false"
		if owner {
			isOwned = "true"
		}
		body := `{"path":"` + albumActionPhoto + `","kind":"file","ownedByCaller":` + isOwned + `}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	return galleryController{store: store, files: files, auth: authStub{session: browserauth.Session{UserID: user}}}, id, &calls
}

func TestAlbumOwnerCanDeleteFriendsFile(t *testing.T) {
	controller, id, calls := mustAlbumActionController(t, "alice", false)
	input := &albumFileInput{ID: id}
	input.Authorization = "Bearer test-token"
	input.Body.Path = albumActionPhoto
	if _, err := controller.deleteAlbumFile(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 || (*calls)[0] != "DELETE /stat"+albumActionPhoto {
		t.Fatalf("owner file service calls = %v", *calls)
	}
}

func TestAlbumUploaderDeleteRequiresFileServiceOwnership(t *testing.T) {
	controller, id, calls := mustAlbumActionController(t, "bob", false)
	input := &albumFileInput{ID: id}
	input.Authorization = "Bearer test-token"
	input.Body.Path = albumActionPhoto
	_, err := controller.deleteAlbumFile(t.Context(), input)
	status, ok := err.(interface{ GetStatus() int })
	if !ok || status.GetStatus() != http.StatusForbidden || len(*calls) != 1 || !strings.HasPrefix((*calls)[0], "GET ") {
		t.Fatalf("unowned file deletion returned %v, calls = %v", err, *calls)
	}
}

func TestAlbumUploaderCannotRequestAIForAnotherUploadFolder(t *testing.T) {
	controller, id, calls := mustAlbumActionController(t, "carol", true)
	_, err := controller.imageAIGallery(t.Context(), id, "carol", "test-token", albumActionPhoto)
	status, ok := err.(interface{ GetStatus() int })
	if !ok || status.GetStatus() != http.StatusForbidden || len(*calls) != 0 {
		t.Fatalf("other uploader's AI request returned %v, calls = %v", err, *calls)
	}
}

func TestAlbumUploaderCanDeleteTheirFile(t *testing.T) {
	controller, id, calls := mustAlbumActionController(t, "bob", true)
	input := &albumFileInput{ID: id}
	input.Authorization = "Bearer test-token"
	input.Body.Path = albumActionPhoto
	if _, err := controller.deleteAlbumFile(t.Context(), input); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 2 || (*calls)[1] != "DELETE /stat"+albumActionPhoto+"?owner=caller" {
		t.Fatalf("uploader file service calls = %v", *calls)
	}
}

// TestAlbumUploaderCanRequestAIForTheirUnindexedPhoto exercises first-use indexing.
func TestAlbumUploaderCanRequestAIForTheirUnindexedPhoto(t *testing.T) {
	controller, id, _ := mustAlbumActionController(t, "bob", true)
	if _, err := controller.store.db.ExecContext(t.Context(), `DELETE FROM gallery_media WHERE gallery_id=? AND path=?`, id, albumActionPhoto); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.imageAIGallery(t.Context(), id, "bob", "test-token", albumActionPhoto); err != nil {
		t.Fatal(err)
	}
	if err := controller.authorizeQueuedImage(t.Context(), id, "bob", albumActionPhoto); err != nil {
		t.Fatalf("authorized photo was not registered for the AI job: %v", err)
	}
}
