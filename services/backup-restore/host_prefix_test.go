package backuprestore

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestPrefixedSnapshotPaths checks that absolute symlinks are archived in host spelling.
func TestPrefixedSnapshotPaths(t *testing.T) {
	store, spec := mustPrefixedStore(t)
	version := mustPrefixedBackup(t, store, spec)
	archive, err := store.OpenVersion(spec.Application, version)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	paths, err := ArchivePaths(archive)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"etc/example.conf", "etc/example.link", "metadata.json"}; !reflect.DeepEqual(paths, want) {
		t.Fatalf("snapshot paths = %v, want %v", paths, want)
	}
}

// TestPrefixedDiffPath checks that diff reports the host path for a changed file.
func TestPrefixedDiffPath(t *testing.T) {
	store, spec := mustPrefixedStore(t)
	version := mustPrefixedBackup(t, store, spec)
	mustWritePrefixedConfig(t, store, "changed")
	got, err := store.Diff(spec, version)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Difference{{Path: "/etc/example.conf", Status: "changed"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("diff = %v, want %v", got, want)
	}
}

// TestPrefixedRestore checks that restore writes into the mounted host directory.
func TestPrefixedRestore(t *testing.T) {
	store, spec := mustPrefixedStore(t)
	version := mustPrefixedBackup(t, store, spec)
	mustWritePrefixedConfig(t, store, "changed")
	if err := store.Restore(spec, version, ReplaceMode); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(store.hostPath("/etc/example.conf"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "original" {
		t.Fatalf("restored file = %q, want original", got)
	}
}

// mustPrefixedStore creates a synthetic host filesystem with an absolute configuration symlink.
func mustPrefixedStore(t *testing.T) (Store, Spec) {
	t.Helper()
	root := t.TempDir()
	store := Store{Root: filepath.Join(root, "store"), HostPrefix: filepath.Join(root, "host")}
	if err := os.MkdirAll(store.hostPath("/etc"), 0o700); err != nil {
		t.Fatal(err)
	}
	mustWritePrefixedConfig(t, store, "original")
	if err := os.Symlink("/etc/example.conf", store.hostPath("/etc/example.link")); err != nil {
		t.Fatal(err)
	}
	return store, Spec{Application: "example", Selections: []Selection{{Path: "/etc/example.link"}}}
}

// mustWritePrefixedConfig updates the selected link's target under the synthetic host root.
func mustWritePrefixedConfig(t *testing.T, store Store, contents string) {
	t.Helper()
	if err := os.WriteFile(store.hostPath("/etc/example.conf"), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

// mustPrefixedBackup captures a snapshot for the synthetic host fixture.
func mustPrefixedBackup(t *testing.T, store Store, spec Spec) string {
	t.Helper()
	version, err := store.Backup(spec)
	if err != nil {
		t.Fatal(err)
	}
	return version
}
