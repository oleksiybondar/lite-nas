package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStreamStoragePathMapsHostPath(t *testing.T) {
	t.Parallel()

	prefix := t.TempDir()
	service := &streamService{cfg: serviceConfig{HostPrefix: prefix}}
	got, err := service.storagePath("/home/alice/video.mp4")
	if err != nil {
		t.Fatalf("storagePath() error = %v", err)
	}
	want := filepath.Join(prefix, "home", "alice", "video.mp4")
	if got != want {
		t.Fatalf("storagePath() = %q, want %q", got, want)
	}
}

func TestStreamResolveExistingRestoresHostPath(t *testing.T) {
	t.Parallel()

	prefix := t.TempDir()
	hostFile := filepath.Join(prefix, "home", "alice", "video.mp4")
	if err := os.MkdirAll(filepath.Dir(hostFile), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(hostFile, []byte("video"), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	service := &streamService{cfg: serviceConfig{HostPrefix: prefix}}
	got, err := service.resolveExisting("/home/alice/video.mp4")
	if err != nil {
		t.Fatalf("resolveExisting() error = %v", err)
	}
	want := string(filepath.Separator) + filepath.Join("home", "alice", "video.mp4")
	if got != want {
		t.Fatalf("resolveExisting() = %q, want %q", got, want)
	}
}
