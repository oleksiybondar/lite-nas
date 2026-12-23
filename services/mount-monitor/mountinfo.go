package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"lite-nas/shared/mountinfo"
)

type mountRecord = mountinfo.Record

// parseMountInfo delegates complete snapshot parsing to the shared parser
// used by Antivirus for startup reconciliation and identity checks.
func parseMountInfo(reader io.Reader) (map[uint64]mountRecord, error) {
	return mountinfo.Parse(reader)
}

// mountTableReader reopens the host mount table on each poll and retains
// the bytes of its last valid snapshot. Only the polling worker uses it.
type mountTableReader struct {
	path     string
	current  bytes.Buffer
	previous bytes.Buffer
	haveRead bool
}

// read parses a complete table only when its contents have changed. A nil map
// means that the last successful snapshot is still current.
func (r *mountTableReader) read() (map[uint64]mountRecord, error) {
	file, err := os.Open(filepath.Clean(r.path))
	if err != nil {
		return nil, err
	}
	r.current.Reset()
	_, err = r.current.ReadFrom(file)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}

	data := r.current.Bytes()
	if r.haveRead && bytes.Equal(data, r.previous.Bytes()) {
		return nil, nil
	}
	mounts, err := parseMountInfo(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	r.previous, r.current = r.current, r.previous
	r.haveRead = true
	return mounts, nil
}

// changedMounts returns deterministic actions relative to an earlier complete
// snapshot. The first snapshot is a baseline and is handled by the caller.
func changedMounts(before, after map[uint64]mountRecord, excludedPrefixes []string) []mountChange {
	changes := make([]mountChange, 0)
	for id, previous := range before {
		current, exists := after[id]
		if (exists && current == previous) || isIgnoredMount(previous, excludedPrefixes) {
			continue
		}
		if !exists {
			changes = append(changes, mountChange{action: "unmounted", mount: previous})
		} else if !isIgnoredMount(current, excludedPrefixes) {
			changes = append(changes, mountChange{action: "changed", mount: current})
		}
	}
	for id, current := range after {
		if _, exists := before[id]; !exists && !isIgnoredMount(current, excludedPrefixes) {
			changes = append(changes, mountChange{action: "mounted", mount: current})
		}
	}
	sort.Slice(changes, func(i, j int) bool {
		if changes[i].mount.ID == changes[j].mount.ID {
			return changes[i].action < changes[j].action
		}
		return changes[i].mount.ID < changes[j].mount.ID
	})
	return changes
}

// isIgnoredMount excludes configured paths that do not represent host storage
// lifecycle changes.
func isIgnoredMount(mount mountRecord, excludedPrefixes []string) bool {
	for _, prefix := range excludedPrefixes {
		relative, err := filepath.Rel(prefix, mount.Point)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// mountChange is one state difference queued for lifecycle publication.
type mountChange struct {
	action string
	mount  mountRecord
}
