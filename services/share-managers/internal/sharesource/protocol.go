// Package sharesource defines the private protocol for attaching approved host directories.
package sharesource

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const (
	ContainerRoot   = "/share-sources"
	SocketDirectory = "/run/lite-nas-share-sources"
)

// Request identifies one canonical source directory. Release rolls back a new mount.
type Request struct {
	Path    string `json:"path"`
	Release bool   `json:"release,omitempty"`
}

// Response describes the attachment result.
type Response struct {
	Created bool   `json:"created,omitempty"`
	Error   string `json:"error,omitempty"`
}

const (
	Invalid   = "invalid_directory"
	Protected = "protected_directory"
	Failed    = "attachment_failed"
)

// ValidPath accepts canonical absolute Unix directories other than the host root.
func ValidPath(path string) bool {
	return len(path) <= 4096 && filepath.IsAbs(path) && path != "/" &&
		filepath.Clean(path) == path && utf8.ValidString(path) && !strings.ContainsRune(path, 0)
}

// Overlaps detects protected ancestors and descendants on segment boundaries.
func Overlaps(a, b string) bool {
	return a == "/" || b == "/" || a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// ID maps a host path to a fixed-size name safe for both daemon config formats.
func ID(path string) string {
	digest := sha256.Sum256([]byte(path))
	return hex.EncodeToString(digest[:])
}
