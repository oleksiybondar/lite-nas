package backuprestore

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRestoreSkipsRetiredProfile checks that an older snapshot cannot restore a retired path.
func TestRestoreSkipsRetiredProfile(t *testing.T) {
	store, spec := mustPrefixedStore(t)
	spec.Application = "apparmor"
	retired := "/etc/apparmor.d/usr.sbin.nginx"
	hostRetired := store.hostPath(retired)
	if err := os.MkdirAll(filepath.Dir(hostRetired), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(hostRetired, []byte("retired"), 0o600); err != nil {
		t.Fatal(err)
	}
	spec.Selections = append(spec.Selections, Selection{Path: retired})
	version := mustPrefixedBackup(t, store, spec)

	if err := os.Remove(hostRetired); err != nil {
		t.Fatal(err)
	}
	spec.Selections = spec.Selections[:1]
	spec.Selections = append(spec.Selections, Selection{
		Path: "/etc/apparmor.d/usr.libexec.lite-nas.nginx-container", Optional: true,
	})
	mustWritePrefixedConfig(t, store, "changed")
	if err := store.Restore(spec, version, ReplaceMode); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(hostRetired); !os.IsNotExist(err) {
		t.Fatalf("retired profile should remain absent, stat error = %v", err)
	}
	content, err := os.ReadFile(store.hostPath("/etc/example.conf"))
	if err != nil || string(content) != "original" {
		t.Fatalf("restored file = %q, error = %v", content, err)
	}
}
