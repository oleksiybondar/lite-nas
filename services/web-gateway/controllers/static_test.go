package controllers

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"lite-nas/shared/fileio"
)

// TestPackagedStaticFileRevalidates verifies conditional requests for an on-disk bundle.
func TestPackagedStaticFileRevalidates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.js")
	if err := os.WriteFile(path, []byte("example bundle"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := fileio.NewFileReader(path)
	if err != nil {
		t.Fatal(err)
	}
	controller := staticControllerFixture()
	controller.files.IndexJS = reader
	request := httptest.NewRequest(http.MethodGet, "/assets/index.js", nil)
	request.Header.Set("If-Modified-Since", time.Now().UTC().Add(time.Second).Format(http.TimeFormat))
	recorder := httptest.NewRecorder()

	controller.ServeIndexJS(recorder, request)

	if recorder.Code != http.StatusNotModified || recorder.Body.Len() != 0 {
		t.Fatalf("conditional response = %d, %q, want 304 with no body", recorder.Code, recorder.Body.String())
	}
}

type stubReader struct {
	data []byte
	err  error
}

func (r stubReader) Read() ([]byte, error) {
	return r.data, r.err
}

// Requirements: web-gateway/FR-001, web-gateway/OR-002
func TestStaticControllerServeIndexReturnsHTML(t *testing.T) {
	t.Parallel()

	controller := staticControllerFixture()
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	recorder := httptest.NewRecorder()

	controller.ServeIndex(recorder, request)

	assertStaticResponse(t, recorder, "text/html; charset=utf-8")
}

// Requirements: web-gateway/FR-001, web-gateway/OR-002
func TestStaticControllerServeIndexCSSReturnsCSS(t *testing.T) {
	t.Parallel()

	controller := staticControllerFixture()
	request := httptest.NewRequest(http.MethodGet, "/assets/index.css", nil)
	recorder := httptest.NewRecorder()

	controller.ServeIndexCSS(recorder, request)

	assertStaticResponse(t, recorder, "text/css; charset=utf-8")
}

// Requirements: web-gateway/FR-001, web-gateway/OR-002
func TestStaticControllerServeIndexJSReturnsJavaScript(t *testing.T) {
	t.Parallel()

	controller := staticControllerFixture()
	request := httptest.NewRequest(http.MethodGet, "/assets/index.js", nil)
	recorder := httptest.NewRecorder()

	controller.ServeIndexJS(recorder, request)

	assertStaticResponse(t, recorder, "application/javascript; charset=utf-8")
}

// Requirements: web-gateway/FR-001, web-gateway/OR-002
func TestStaticControllerServeFaviconReturnsIcon(t *testing.T) {
	t.Parallel()

	controller := staticControllerFixture()
	request := httptest.NewRequest(http.MethodGet, "/favicon.ico", nil)
	recorder := httptest.NewRecorder()

	controller.ServeFavicon(recorder, request)

	assertStaticResponse(t, recorder, "image/x-icon")
}
