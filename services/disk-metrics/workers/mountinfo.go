package workers

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// mountEntry stores one parsed mount entry from mountinfo or proc mounts.
type mountEntry struct {
	Major      uint64
	Minor      uint64
	MountPoint string
	Source     string
	Filesystem string
	ReadOnly   bool
}

// mountUsage stores one mount usage calculation derived from statfs.
type mountUsage struct {
	TotalBytes     uint64
	UsedBytes      uint64
	FreeBytes      uint64
	AvailableBytes uint64
	UsedPercent    float64
}

// statFSFunc abstracts mount usage collection for deterministic tests.
type statFSFunc func(path string) (mountUsage, error)

// collectMountEntries reads mountinfo and falls back to /proc/mounts when
// mountinfo cannot be read.
func collectMountEntries(mountInfoPath string, procMountsPath string) ([]mountEntry, error) {
	entries, err := parseMountInfoFile(mountInfoPath)
	if err == nil {
		return entries, nil
	}

	return parseProcMountsFile(procMountsPath)
}

// parseMountInfoFile reads and parses Linux /proc/self/mountinfo.
func parseMountInfoFile(path string) ([]mountEntry, error) {
	content, err := readTrustedFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	return parseMountInfo(string(content))
}

// parseMountInfo parses Linux mountinfo content.
func parseMountInfo(content string) ([]mountEntry, error) {
	scanner := bufio.NewScanner(strings.NewReader(content))
	result := make([]mountEntry, 0)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		entry, err := parseMountInfoLine(line)
		if err != nil {
			return nil, err
		}

		result = append(result, entry)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan mountinfo: %w", err)
	}

	return result, nil
}

// parseMountInfoLine parses one mountinfo line.
func parseMountInfoLine(line string) (mountEntry, error) {
	metadata, filesystem, ok := strings.Cut(line, " - ")
	if !ok {
		return mountEntry{}, fmt.Errorf("mountinfo line missing separator: %q", line)
	}

	var left [6]string
	var right [3]string
	if !takeMountFields(metadata, left[:]) || !takeMountFields(filesystem, right[:]) {
		return mountEntry{}, fmt.Errorf("mountinfo line malformed: %q", line)
	}

	major, minor, err := parseDevNumbers(left[2])
	if err != nil {
		return mountEntry{}, err
	}

	return mountEntry{
		Major:      major,
		Minor:      minor,
		MountPoint: decodeMountField(left[4]),
		Source:     decodeMountField(right[1]),
		Filesystem: right[0],
		ReadOnly:   mountOptionsContain(left[5], right[2], "ro"),
	}, nil
}

// parseProcMountsFile reads and parses Linux /proc/mounts.
func parseProcMountsFile(path string) ([]mountEntry, error) {
	content, err := readTrustedFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	return parseProcMounts(string(content))
}

// parseProcMounts parses Linux /proc/mounts content.
func parseProcMounts(content string) ([]mountEntry, error) {
	scanner := bufio.NewScanner(strings.NewReader(content))
	result := make([]mountEntry, 0)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		var fields [4]string
		if !takeMountFields(line, fields[:]) {
			return nil, fmt.Errorf("proc mounts line malformed: %q", line)
		}

		result = append(result, mountEntry{
			MountPoint: decodeMountField(fields[1]),
			Source:     decodeMountField(fields[0]),
			Filesystem: fields[2],
			ReadOnly:   mountOptionsContain(fields[3], "", "ro"),
		})
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan proc mounts: %w", err)
	}

	return result, nil
}

// takeMountFields fills only the fields used by the caller and skips the tail.
func takeMountFields(input string, fields []string) bool {
	index := 0
	for field := range strings.FieldsSeq(input) {
		fields[index] = field
		index++
		if index == len(fields) {
			return true
		}
	}
	return false
}

// readMountUsage reads filesystem usage using statfs.
func readMountUsage(path string) (mountUsage, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return mountUsage{}, err
	}

	if stat.Bsize <= 0 {
		return mountUsage{}, fmt.Errorf("statfs %s returned invalid block size %d", path, stat.Bsize)
	}

	blockSize := uint64(stat.Bsize)
	total := stat.Blocks * blockSize
	free := stat.Bfree * blockSize
	available := stat.Bavail * blockSize
	used := total - free

	usedPercent := 0.0
	if total > 0 {
		usedPercent = (float64(used) / float64(total)) * 100
	}

	return mountUsage{
		TotalBytes:     total,
		UsedBytes:      used,
		FreeBytes:      free,
		AvailableBytes: available,
		UsedPercent:    usedPercent,
	}, nil
}

// resolveSourceDeviceNode resolves one mount source to a local kernel node when
// the source points directly at or resolves to /dev/<node>.
func resolveSourceDeviceNode(source string) *string {
	return resolveSourceDeviceNodeUnder(source, "")
}

// resolveSourceDeviceNodeUnder resolves device symlinks beneath the host root
// while keeping the returned node name independent of the configured prefix.
func resolveSourceDeviceNodeUnder(source, hostPrefix string) *string {
	if !strings.HasPrefix(source, "/dev/") {
		return nil
	}

	resolved, err := resolveHostSymlinks(hostPrefix, source)
	if err == nil {
		relative, relErr := filepath.Rel(hostPath(hostPrefix, "/dev"), resolved)
		if relErr == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			node := filepath.Base(resolved)
			return &node
		}
	}

	trimmed := strings.TrimPrefix(source, "/dev/")
	if !strings.Contains(trimmed, "/") {
		node := filepath.Base(source)
		return &node
	}

	return nil
}

// resolveHostSymlinks resolves links under a mounted host root, remapping
// absolute link targets beneath the same prefix instead of the container root.
func resolveHostSymlinks(prefix, path string) (string, error) {
	root := filepath.Clean(prefix)
	if root == "." || root == "" {
		root = string(filepath.Separator)
	}
	current := hostPath(root, path)

	for depth := 0; depth < 40; depth++ {
		relative, err := filepath.Rel(root, current)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return "", fmt.Errorf("resolve host path %q outside root %q", current, root)
		}
		components := strings.Split(relative, string(filepath.Separator))
		candidate := root
		followed := false
		for index, component := range components {
			if component == "." || component == "" {
				continue
			}
			candidate = filepath.Join(candidate, component)
			info, err := os.Lstat(candidate)
			if err != nil {
				return "", err
			}
			if info.Mode()&os.ModeSymlink == 0 {
				continue
			}
			target, err := os.Readlink(candidate)
			if err != nil {
				return "", err
			}
			if filepath.IsAbs(target) {
				candidate = hostPath(root, target)
			} else {
				candidate = filepath.Join(filepath.Dir(candidate), target)
			}
			if remaining := components[index+1:]; len(remaining) > 0 {
				candidate = filepath.Join(candidate, filepath.Join(remaining...))
			}
			current = filepath.Clean(candidate)
			followed = true
			break
		}
		if !followed {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("too many symlinks resolving host path %q", path)
}

// hostPath joins an absolute host path beneath a configured root.
func hostPath(prefix, path string) string {
	if prefix == "" {
		return path
	}
	return filepath.Join(prefix, strings.TrimLeft(path, string(filepath.Separator)))
}

// parseDevNumbers parses one "<major>:<minor>" string.
func parseDevNumbers(value string) (uint64, uint64, error) {
	majorText, minorText, ok := strings.Cut(value, ":")
	if !ok {
		return 0, 0, fmt.Errorf("parse dev numbers %q: missing separator", value)
	}

	major, err := strconv.ParseUint(majorText, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parse major %q: %w", majorText, err)
	}

	minor, err := strconv.ParseUint(minorText, 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parse minor %q: %w", minorText, err)
	}

	return major, minor, nil
}

// mountOptionsContain reports whether either option list contains one key.
func mountOptionsContain(primary string, secondary string, key string) bool {
	return commaListContains(primary, key) || commaListContains(secondary, key)
}

// commaListContains reports whether one comma-separated option string contains
// the provided key.
func commaListContains(options string, key string) bool {
	for option := range strings.SplitSeq(options, ",") {
		if option == key {
			return true
		}
	}

	return false
}

// mountFieldReplacer decodes escapes shared by both mount sources.
var mountFieldReplacer = strings.NewReplacer(
	`\\`, `\`,
	`\040`, " ",
	`\011`, "\t",
	`\012`, "\n",
	`\134`, `\`,
)

// decodeMountField decodes octal-escaped mountinfo and proc-mounts fields.
func decodeMountField(value string) string {
	if !strings.ContainsRune(value, '\\') {
		return value
	}
	return mountFieldReplacer.Replace(value)
}
