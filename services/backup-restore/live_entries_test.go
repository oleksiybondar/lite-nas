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

// TestArchiveSkipsDaemonRuntimeSocket checks that each runtime socket is omitted from its snapshot.
func TestArchiveSkipsDaemonRuntimeSocket(t *testing.T) {
	for _, test := range []struct {
		application string
		root        string
		socket      string
		want        []string
	}{
		{
			"postfix", "/var/spool/postfix", "/var/spool/postfix/private/anvil",
			[]string{"metadata.json", "var/spool/postfix", "var/spool/postfix/private"},
		},
		{
			"samba-manager", "/var/lib/samba", "/var/lib/samba/lock/msg.sock/28",
			[]string{"metadata.json", "var/lib/samba", "var/lib/samba/lock", "var/lib/samba/lock/msg.sock"},
		},
	} {
		t.Run(test.application, func(t *testing.T) {
			store := mustShortHostStore(t)
			if err := os.MkdirAll(filepath.Dir(store.hostPath(test.socket)), 0o700); err != nil {
				t.Fatal(err)
			}
			spec := Spec{Application: test.application, Selections: []Selection{{Path: test.root, Directory: true}}}
			mustListenUnix(t, store.hostPath(test.socket))
			version := mustPrefixedBackup(t, store, spec)
			paths := mustVersionArchivePaths(t, store, spec.Application, version)
			if !reflect.DeepEqual(paths, test.want) {
				t.Fatalf("snapshot paths = %v, want %v", paths, test.want)
			}
		})
	}
}

// mustListenUnix creates a live socket for the duration of a test.
func mustListenUnix(t *testing.T, path string) {
	t.Helper()
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
}

// mustVersionArchivePaths reads the members of a snapshot created by a test.
func mustVersionArchivePaths(t *testing.T, store Store, application, version string) []string {
	t.Helper()
	archive, err := store.OpenVersion(application, version)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	paths, err := ArchivePaths(archive)
	if err != nil {
		t.Fatal(err)
	}
	return paths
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

// mustShortHostStore creates an isolated host prefix short enough for Unix sockets.
func mustShortHostStore(t *testing.T) Store {
	t.Helper()
	root, err := os.MkdirTemp("", "br-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	return Store{Root: filepath.Join(root, "store"), HostPrefix: filepath.Join(root, "host")}
}

// mustPostfixQueue creates isolated Postfix state for restore tests.
func mustPostfixQueue(t *testing.T) (Store, Spec) {
	t.Helper()
	store := mustShortHostStore(t)
	const queue = "/var/spool/postfix"
	if err := os.MkdirAll(store.hostPath(queue+"/private"), 0o700); err != nil {
		t.Fatal(err)
	}
	return store, Spec{Application: "postfix", Selections: []Selection{{Path: queue, Directory: true}}}
}
