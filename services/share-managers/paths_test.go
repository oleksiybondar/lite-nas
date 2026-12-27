package sharemanagers

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// TestAllowedPathRejectsSymlink verifies that a link cannot authorize an outside directory.
func TestAllowedPathRejectsSymlink(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "outside")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if err := allowedPath(link, []string{root}); err == nil {
		t.Fatal("allowed a link to a directory outside the share root")
	}
}

// TestContainerSharePath verifies the host alias maps only canonical paths in the mounted tree.
func TestContainerSharePath(t *testing.T) {
	const hostRoot = "/srv/lite-nas/shares/nfs"
	for _, test := range []struct{ path, want string }{
		{hostRoot, "/shares"},
		{hostRoot + "/media", "/shares/media"},
		{"/shares/media", "/shares/media"},
		{hostRoot + "-backup/media", hostRoot + "-backup/media"},
		{hostRoot + "/../private", hostRoot + "/../private"},
		{hostRoot + "/media/", hostRoot + "/media/"},
	} {
		if got := containerSharePath(test.path, hostRoot); got != test.want {
			t.Errorf("containerSharePath(%q, %q) = %q, want %q", test.path, hostRoot, got, test.want)
		}
	}
}

// TestProtectedShareSource checks both host paths and their existing container aliases.
func TestProtectedShareSource(t *testing.T) {
	protected, err := protectedSharePaths([]string{"/etc", "/pool/private"})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		path, root string
		blocked    bool
	}{
		{"/etc/passwd", "/pool", true},
		{"/pool", "/pool", true},
		{"/shares", "/pool", true},
		{"/shares/private/sub", "/pool", true},
		{"/pool/private-data", "/pool", false},
		{"/shares/media", "/pool", false},
	} {
		_, err := allowedShareSource(test.path, test.root, protected)
		if got := errors.Is(err, errProtectedShareDirectory); got != test.blocked {
			t.Errorf("path %q in %q: blocked = %v, want %v", test.path, test.root, got, test.blocked)
		}
	}
}
