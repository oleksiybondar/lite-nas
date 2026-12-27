package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteStatPathRejectsDirectory(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "album")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	service := mustService(t, root, mutationRequests())
	response := mustWorkflowRequest(t, service, http.MethodDelete, "/stat"+path, "", nil)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("file-only deletion status = %d, want %d", response.Code, http.StatusBadRequest)
	}
}
