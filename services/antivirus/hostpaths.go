package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"lite-nas/shared/mountinfo"
)

// hostPathInContainer maps a clean host path through the configured bind mount.
func hostPathInContainer(hostPrefix, hostPath string) (string, error) {
	if !filepath.IsAbs(hostPrefix) || filepath.Clean(hostPrefix) != hostPrefix {
		return "", fmt.Errorf("host prefix must be an absolute clean path")
	}
	if !filepath.IsAbs(hostPath) || filepath.Clean(hostPath) != hostPath {
		return "", fmt.Errorf("host path must be an absolute clean path")
	}
	if hostPrefix == "/" {
		return hostPath, nil
	}
	return filepath.Join(hostPrefix, strings.TrimPrefix(hostPath, string(os.PathSeparator))), nil
}

// hostScanOutput restores host paths in scanner output exposed to callers.
func hostScanOutput(output, hostPrefix string) string {
	if hostPrefix == "/" {
		return output
	}
	return strings.ReplaceAll(output, hostPrefix+string(os.PathSeparator), string(os.PathSeparator))
}

// hostMountPoint removes the configured bind-mount prefix from a container
// mount point, returning false for paths outside the host filesystem mount.
func hostMountPoint(hostPrefix, containerPoint string) (string, bool) {
	if !filepath.IsAbs(hostPrefix) || filepath.Clean(hostPrefix) != hostPrefix ||
		!filepath.IsAbs(containerPoint) || filepath.Clean(containerPoint) != containerPoint {
		return "", false
	}
	if hostPrefix == "/" {
		return containerPoint, true
	}
	relative, err := filepath.Rel(hostPrefix, containerPoint)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
		return "", false
	}
	if relative == "." {
		return "/", true
	}
	return filepath.Join(string(os.PathSeparator), relative), true
}

// hostMounts translates the current container namespace mount snapshot to host
// paths and fails closed unless the configured host root is actually mounted.
func hostMounts(mounts map[uint64]mountinfo.Record, hostPrefix string) (map[uint64]mountinfo.Record, error) {
	translated := make(map[uint64]mountinfo.Record)
	rootMounted := hostPrefix == "/"
	for id, mount := range mounts {
		hostPoint, ok := hostMountPoint(hostPrefix, mount.Point)
		if !ok {
			continue
		}
		mount.Point = hostPoint
		translated[id] = mount
		if hostPoint == "/" {
			rootMounted = true
		}
	}
	if !rootMounted {
		return nil, fmt.Errorf("host filesystem is not mounted at %q", hostPrefix)
	}
	return translated, nil
}

// readHostMounts reads and translates the current container namespace snapshot.
func readHostMounts(hostPrefix string) (map[uint64]mountinfo.Record, error) {
	mounts, err := mountinfo.ReadCurrent()
	if err != nil {
		return nil, err
	}
	return hostMounts(mounts, hostPrefix)
}
