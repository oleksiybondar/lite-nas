package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	contract "lite-nas/shared/contracts/zfsmanager"
	"lite-nas/shared/parsers/zfs/tsvbase"
)

var (
	poolName      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,254}$`)
	componentName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.:-]{0,254}$`)
	sizeValue     = regexp.MustCompile(`^[1-9][0-9]*(?:K|M|G|T|P)$`)
)

// zfsRunner executes fixed ZFS commands in the host mount namespace. Its
// container receives host /dev, /proc, and /sys views plus /dev/zfs and the
// SYS_ADMIN and SYS_CHROOT capabilities. That access is intentionally host
// privileged: it lets nsenter reach the host root and use host ZFS tools.
type zfsRunner struct{}

// runCommand enters the host mount namespace and root before invoking a fixed
// host binary without a shell. The caller validates operands first; output is
// bounded so a privileged host command cannot exhaust service memory.
func (zfsRunner) runCommand(ctx context.Context, binary string, args ...string) (string, error) {
	// A host mount namespace without the host root would resolve mountpoints
	// against the container overlay instead of the host filesystem.
	command := exec.CommandContext(ctx, "/usr/bin/nsenter", append([]string{"--mount=/proc/1/ns/mnt", "--root=/proc/1/root", "--wdns=/", "--", binary}, args...)...)
	output, err := command.Output()
	// Full property inventories can be much larger than the compact list output.
	if len(output) > 32*1024*1024 {
		return "", fmt.Errorf("ZFS output exceeds limit")
	}
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) {
			return "", fmt.Errorf("%s failed: %w: %s", filepath.Base(binary), err, strings.TrimSpace(string(exitError.Stderr)))
		}
		return "", fmt.Errorf("%s failed: %w", filepath.Base(binary), err)
	}
	return string(output), nil
}

// validName accepts a pool or ZFS object name without command option ambiguity.
func validName(kind, name string) bool {
	if len(name) == 0 || len(name) > 255 || strings.Contains(name, "..") || strings.Contains(name, "//") {
		return false
	}
	if kind == "snapshot" {
		base, snap, ok := strings.Cut(name, "@")
		return ok && !strings.Contains(snap, "@") && componentName.MatchString(snap) &&
			(validName("pool", base) || validName("dataset", base))
	}
	parts := strings.Split(name, "/")
	if !poolName.MatchString(parts[0]) || strings.EqualFold(parts[0], "mirror") || strings.EqualFold(parts[0], "raidz") {
		return false
	}
	for _, part := range parts[1:] {
		if !componentName.MatchString(part) {
			return false
		}
	}
	switch kind {
	case "pool":
		return len(parts) == 1 && !strings.Contains(name, "@")
	case "dataset", "volume":
		return len(parts) >= 2 && !strings.Contains(name, "@")
	default:
		return false
	}
}

// devicePath resolves one explicit host device path and rejects non-block devices.
func devicePath(path string) (string, error) {
	if !strings.HasPrefix(path, "/dev/") || filepath.Clean(path) != path || strings.Contains(path, "..") || strings.HasPrefix(filepath.Base(path), "-") {
		return "", fmt.Errorf("invalid device path")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(resolved, "/dev/") {
		return "", fmt.Errorf("device escapes /dev")
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeDevice == 0 || info.Mode()&os.ModeCharDevice != 0 {
		return "", fmt.Errorf("not a block device")
	}
	return resolved, nil
}

// list returns pool and ZFS object inventories using tab separated machine output.
func (runner zfsRunner) list(ctx context.Context) ([]contract.Item, error) {
	items := []contract.Item{}
	positions := map[string]int{}
	pools, err := runner.runCommand(ctx, "/usr/sbin/zpool", "list", "-Hp", "-o", "name,size,alloc,free,health")
	if err != nil {
		return nil, err
	}
	poolRows, err := tsvbase.ParseRows(pools, []string{"name", "size", "alloc", "free", "health"})
	if err != nil {
		return nil, err
	}
	for _, row := range poolRows {
		positions["pool:"+row["name"]] = len(items)
		items = append(items, contract.Item{Name: row["name"], Kind: "pool", Size: row["size"], Used: row["alloc"], Available: row["free"], Health: row["health"], Devices: []string{}, Properties: map[string]string{}})
	}
	objects, err := runner.runCommand(ctx, "/usr/sbin/zfs", "list", "-Hp", "-t", "filesystem,volume,snapshot", "-o", "name,type,used,available,referenced,mountpoint,volsize")
	if err != nil {
		return nil, err
	}
	objectRows, err := tsvbase.ParseRows(objects, []string{"name", "type", "used", "available", "referenced", "mountpoint", "volsize"})
	if err != nil {
		return nil, err
	}
	for _, row := range objectRows {
		kind := map[string]string{"filesystem": "dataset", "volume": "volume", "snapshot": "snapshot"}[row["type"]]
		if kind == "" {
			continue
		}
		positions[kind+":"+row["name"]] = len(items)
		items = append(items, newZFSObjectItem(row, kind))
	}
	poolProperties, err := runner.runCommand(ctx, "/usr/sbin/zpool", "get", "-Hp", "all")
	if err != nil {
		return nil, err
	}
	if err := addProperties(items, positions, "pool", poolProperties); err != nil {
		return nil, err
	}
	objectProperties, err := runner.runCommand(ctx, "/usr/sbin/zfs", "get", "-Hp", "-t", "filesystem,volume,snapshot", "all")
	if err != nil {
		return nil, err
	}
	if err := addObjectProperties(items, positions, objectProperties); err != nil {
		return nil, err
	}
	status, err := runner.runCommand(ctx, "/usr/sbin/zpool", "status", "-P")
	if err != nil {
		return nil, err
	}
	addPoolDevices(items, positions, status)
	return items, nil
}

// newZFSObjectItem builds a non-pool item with JSON-safe empty collections.
func newZFSObjectItem(row map[string]string, kind string) contract.Item {
	return contract.Item{
		Name:       row["name"],
		Kind:       kind,
		Used:       row["used"],
		Available:  row["available"],
		Referenced: row["referenced"],
		Mountpoint: row["mountpoint"],
		Volsize:    row["volsize"],
		Devices:    []string{},
		Properties: map[string]string{},
	}
}

// addProperties attaches tabular zpool get output to its pool cards.
func addProperties(items []contract.Item, positions map[string]int, kind, output string) error {
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			return fmt.Errorf("invalid ZFS property row")
		}
		if position, ok := positions[kind+":"+fields[0]]; ok {
			items[position].Properties[fields[1]] = fields[2]
		}
	}
	return nil
}

// addObjectProperties attaches each filesystem, volume, and snapshot property by name.
func addObjectProperties(items []contract.Item, positions map[string]int, output string) error {
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != 4 {
			return fmt.Errorf("invalid ZFS property row")
		}
		kind := "dataset"
		if strings.Contains(fields[0], "@") {
			kind = "snapshot"
		} else if _, ok := positions["volume:"+fields[0]]; ok {
			kind = "volume"
		}
		if position, ok := positions[kind+":"+fields[0]]; ok {
			items[position].Properties[fields[1]] = fields[2]
		}
	}
	return nil
}

// addPoolDevices extracts device paths from the config sections of zpool status -P.
func addPoolDevices(items []contract.Item, positions map[string]int, output string) {
	pool := ""
	inConfig := false
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "pool: ") {
			pool = strings.TrimSpace(strings.TrimPrefix(trimmed, "pool: "))
			inConfig = false
			continue
		}
		if trimmed == "config:" {
			inConfig = true
			continue
		}
		if strings.HasPrefix(trimmed, "errors:") {
			inConfig = false
		}
		if !inConfig {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "/dev/") {
			continue
		}
		if position, ok := positions["pool:"+pool]; ok {
			items[position].Devices = append(items[position].Devices, fields[0])
		}
	}
}

// create creates a single pool vdev, dataset, zvol, or snapshot.
func (runner zfsRunner) create(ctx context.Context, request contract.CreateRequest) error {
	if !validName(request.Kind, request.Name) {
		return fmt.Errorf("invalid ZFS name")
	}
	switch request.Kind {
	case "pool":
		count := len(request.Devices)
		if (request.Layout == "single" && count != 1) || (request.Layout == "mirror" && count < 2) || (request.Layout == "raidz" && count < 3) {
			return fmt.Errorf("invalid pool layout or device count")
		}
		args := []string{"create", "-m", "/mnt/" + request.Name, request.Name}
		if request.Layout != "single" {
			args = append(args, request.Layout)
		}
		seen := map[string]bool{}
		for _, path := range request.Devices {
			resolved, err := devicePath(path)
			if err != nil {
				return err
			}
			if seen[resolved] {
				return fmt.Errorf("duplicate pool device")
			}
			seen[resolved] = true
			args = append(args, resolved)
		}
		_, err := runner.runCommand(ctx, "/usr/sbin/zpool", args...)
		return err
	case "dataset":
		_, err := runner.runCommand(ctx, "/usr/sbin/zfs", "create", request.Name)
		return err
	case "volume":
		if !sizeValue.MatchString(request.Size) {
			return fmt.Errorf("invalid volume size")
		}
		_, err := runner.runCommand(ctx, "/usr/sbin/zfs", "create", "-V", request.Size, request.Name)
		return err
	case "snapshot":
		args := []string{"snapshot"}
		if request.Recursive {
			args = append(args, "-r")
		}
		_, err := runner.runCommand(ctx, "/usr/sbin/zfs", append(args, request.Name)...)
		return err
	}
	return fmt.Errorf("invalid ZFS kind")
}

// remove destroys one named object without force or recursive flags.
func (runner zfsRunner) remove(ctx context.Context, request contract.DeleteRequest) error {
	if !validName(request.Kind, request.Name) {
		return fmt.Errorf("invalid ZFS name")
	}
	binary := "/usr/sbin/zfs"
	if request.Kind == "pool" {
		binary = "/usr/sbin/zpool"
	}
	_, err := runner.runCommand(ctx, binary, "destroy", request.Name)
	return err
}

// set changes a small, explicit property set with validated values.
func (runner zfsRunner) set(ctx context.Context, request contract.SetRequest) error {
	if !validName(request.Kind, request.Name) {
		return fmt.Errorf("invalid ZFS name")
	}
	allowed := map[string]map[string]string{
		"pool":    {"autoreplace": "on|off", "autoexpand": "on|off"},
		"dataset": {"compression": "off|lz4|zstd|gzip", "atime": "on|off", "readonly": "on|off", "quota": "size", "mountpoint": "path"},
		"volume":  {"compression": "off|lz4|zstd|gzip", "readonly": "on|off", "volsize": "size"},
	}
	rule := allowed[request.Kind][request.Property]
	if rule == "" {
		return fmt.Errorf("unsupported property")
	}
	valid := false
	switch rule {
	case "size":
		valid = sizeValue.MatchString(request.Value)
	case "path":
		valid = strings.HasPrefix(request.Value, "/mnt/") && filepath.Clean(request.Value) == request.Value && !strings.ContainsAny(request.Value, "\n\r\t")
	default:
		valid = strings.Contains("|"+rule+"|", "|"+request.Value+"|")
	}
	if !valid {
		return fmt.Errorf("invalid property value")
	}
	binary := "/usr/sbin/zfs"
	if request.Kind == "pool" {
		binary = "/usr/sbin/zpool"
	}
	_, err := runner.runCommand(ctx, binary, "set", request.Property+"="+request.Value, request.Name)
	return err
}
