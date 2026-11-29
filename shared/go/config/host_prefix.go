package config

import (
	"fmt"
	"path/filepath"
	"strings"

	"gopkg.in/ini.v1"
)

const DefaultHostPrefix = "/mnt/host"

// HostPrefix reads a section's host_prefix key and validates its absolute
// filesystem path, defaulting to the shared container mount location.
func HostPrefix(section *ini.Section) (string, error) {
	prefix := section.Key("host_prefix").MustString(DefaultHostPrefix)
	if !filepath.IsAbs(prefix) || filepath.Clean(prefix) != prefix {
		return "", fmt.Errorf("%s host_prefix must be an absolute clean path", section.Name())
	}
	return prefix, nil
}

// HostPath joins a fixed absolute host path beneath its configured root.
func HostPath(prefix, path string) string {
	return filepath.Join(prefix, strings.TrimLeft(path, string(filepath.Separator)))
}
