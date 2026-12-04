package sharemanagers

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// pathOperand excludes syntax with special meaning in either daemon's configuration.
var pathOperand = regexp.MustCompile(`^/[A-Za-z0-9._ /-]+$`)

var (
	errShareDirectory          = errors.New("invalid share directory")
	errProtectedShareDirectory = errors.New("the directory overlaps a protected host path")
)

// protectedSharePaths validates administrator-configured canonical host paths.
func protectedSharePaths(entries []string) ([]string, error) {
	var protected []string
	for _, entry := range entries {
		path := strings.TrimSpace(entry)
		if path == "" {
			continue
		}
		if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.ContainsRune(path, 0) {
			return nil, errors.New("protected_paths must contain canonical absolute host paths")
		}
		protected = append(protected, path)
	}
	return protected, nil
}

// allowedShareSource maps a host path and checks it against both the mount and the host exclusions.
func allowedShareSource(path, hostRoot string, protected []string) (string, error) {
	mapped := containerSharePath(path, hostRoot)
	if hostRoot != "" && (mapped == "/shares" || strings.HasPrefix(mapped, "/shares/")) {
		path = hostRoot + strings.TrimPrefix(mapped, "/shares")
	}
	clean := filepath.Clean(path)
	for _, blocked := range protected {
		if pathsOverlap(clean, blocked) {
			return "", errProtectedShareDirectory
		}
	}
	return mapped, nil
}

// pathsOverlap matches ancestors or descendants at path-segment boundaries.
func pathsOverlap(a, b string) bool {
	return a == "/" || b == "/" || a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

// containerSharePath translates a canonical path under the host bind mount to its container path.
func containerSharePath(path, hostRoot string) string {
	if hostRoot == "" || filepath.Clean(path) != path {
		return path
	}
	if path == hostRoot {
		return "/shares"
	}
	if relative, ok := strings.CutPrefix(path, hostRoot+"/"); ok {
		return "/shares/" + relative
	}
	return path
}

// shareRoots resolves the read-only, administrator-configured directory allowlist.
func shareRoots(entries []string) ([]string, error) {
	var roots []string
	for _, entry := range entries {
		path, err := existingDirectory(strings.TrimSpace(entry))
		if err != nil || path == "/" {
			return nil, errors.New("invalid configured sharing root")
		}
		roots = append(roots, path)
	}
	if len(roots) == 0 {
		return nil, errors.New("no sharing roots configured")
	}
	return roots, nil
}

// existingDirectory accepts only existing absolute canonical directory paths.
func existingDirectory(path string) (string, error) {
	if !pathOperand.MatchString(path) || filepath.Clean(path) != path || strings.TrimSpace(path) != path {
		return "", errors.New("invalid share directory")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || resolved != path {
		return "", errors.New("share path must exist and contain no symlinks")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return "", errors.New("share path must be a directory")
	}
	return path, nil
}

// allowedPath requires the resolved directory to be beneath an approved mount.
func allowedPath(path string, roots []string) error {
	resolved, err := existingDirectory(path)
	if err != nil {
		return fmt.Errorf("%w: %w", errShareDirectory, err)
	}
	for _, root := range roots {
		if resolved == root || strings.HasPrefix(resolved, root+"/") {
			return nil
		}
	}
	return fmt.Errorf("%w: directory is outside the configured sharing roots", errShareDirectory)
}
