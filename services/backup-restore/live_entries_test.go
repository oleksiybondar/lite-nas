package backuprestore

import (
	"net"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
)

// TestRestoreDistributionModprobeLink restores the link without mounting its package-owned target.
func TestRestoreDistributionModprobeLink(t *testing.T) {
	root := t.TempDir()
	store := Store{Root: filepath.Join(root, "store"), HostPrefix: filepath.Join(root, "host")}
	const hostPath = "/etc/modprobe.d/blacklist-oss.conf"
	const target = "/lib/linux-sound-base/noOSS.modprobe.conf"
	link := store.hostPath(hostPath)
	if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	spec := Spec{Application: "kernel-hardening", Selections: []Selection{{Path: hostPath}}}
	version := mustPrefixedBackup(t, store, spec)
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := store.Restore(spec, version, ReplaceMode); err != nil {
		t.Fatal(err)
	}
	got, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if got != target {
		t.Fatalf("restored link = %q, want %q", got, target)
	}
}

// TestPostfixArchiveSkipsLiveSocket checks that the snapshot contains queue directories only.
func TestPostfixArchiveSkipsLiveSocket(t *testing.T) {
	store, spec := mustPostfixQueue(t)
	listener, err := net.Listen("unix", store.hostPath("/var/spool/postfix/private/anvil"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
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
	want := []string{"metadata.json", "var/spool/postfix", "var/spool/postfix/private"}
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("snapshot paths = %v", paths)
	}
}

// TestPostfixReplaceKeepsLiveFIFO checks that an endpoint created after backup survives replacement.
func TestPostfixReplaceKeepsLiveFIFO(t *testing.T) {
	store, spec := mustPostfixQueue(t)
	version := mustPrefixedBackup(t, store, spec)
	fifo := store.hostPath("/var/spool/postfix/public/pickup")
	if err := os.Mkdir(filepath.Dir(fifo), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := store.Restore(spec, version, ReplaceMode); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(fifo)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeNamedPipe == 0 {
		t.Fatalf("mode = %v, want FIFO", info.Mode())
	}
}

// mustPostfixQueue creates an isolated queue with a short path suitable for Unix sockets.
func mustPostfixQueue(t *testing.T) (Store, Spec) {
	t.Helper()
	root, err := os.MkdirTemp("", "br-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	store := Store{Root: filepath.Join(root, "store"), HostPrefix: filepath.Join(root, "host")}
	const queue = "/var/spool/postfix"
	if err := os.MkdirAll(store.hostPath(queue+"/private"), 0o700); err != nil {
		t.Fatal(err)
	}
	return store, Spec{Application: "postfix", Selections: []Selection{{Path: queue, Directory: true}}}
}
