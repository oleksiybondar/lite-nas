package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoragePathMapsHostPath(t *testing.T) {
	t.Parallel()

	prefix := t.TempDir()
	service := &fileService{cfg: serviceConfig{HostPrefix: prefix}}
	got, err := service.storagePath("/home/alice/photo.jpg")
	if err != nil {
		t.Fatalf("storagePath() error = %v", err)
	}
	want := filepath.Join(prefix, "home", "alice", "photo.jpg")
	if got != want {
		t.Fatalf("storagePath() = %q, want %q", got, want)
	}
}

func TestResolveExistingMapsAndRestoresHostPath(t *testing.T) {
	t.Parallel()

	prefix := t.TempDir()
	hostFile := filepath.Join(prefix, "home", "alice", "photo.jpg")
	if err := os.MkdirAll(filepath.Dir(hostFile), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(hostFile, []byte("image"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	service := &fileService{cfg: serviceConfig{HostPrefix: prefix}}
	got, err := service.resolveExisting("/home/alice/photo.jpg")
	if err != nil {
		t.Fatalf("resolveExisting() error = %v", err)
	}
	want := string(filepath.Separator) + filepath.Join("home", "alice", "photo.jpg")
	if got != want {
		t.Fatalf("resolveExisting() = %q, want %q", got, want)
	}
}
