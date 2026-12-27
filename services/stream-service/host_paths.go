package main

import (
	"path/filepath"

	"lite-nas/shared/config"
	"lite-nas/shared/fileaccess"
)

// storagePrefix returns the host mount prefix, with native execution as the zero-value default.
func (s *streamService) storagePrefix() string {
	if s.cfg.HostPrefix == "" {
		return string(filepath.Separator)
	}
	return s.cfg.HostPrefix
}

// storagePath maps a validated host-namespace path into the container's filesystem view.
func (s *streamService) storagePath(path string) (string, error) {
	if err := fileaccess.ValidateHostPath(path); err != nil {
		return "", err
	}
	mapped := config.HostPath(s.storagePrefix(), path)
	if err := fileaccess.ValidateHostPath(mapped); err != nil {
		return "", err
	}
	return mapped, nil
}

// hostPath restores the public host spelling for a path returned by the mapped filesystem.
func (s *streamService) hostPath(path string) (string, error) {
	return config.HostPathFrom(s.storagePrefix(), path)
}

// resolveExisting canonicalizes a host path using the container's mapped host mount.
func (s *streamService) resolveExisting(path string) (string, error) {
	mapped, err := s.storagePath(path)
	if err != nil {
		return "", err
	}
	resolved, err := fileaccess.ResolveExisting(mapped)
	if err != nil {
		return "", err
	}
	return s.hostPath(resolved)
}
