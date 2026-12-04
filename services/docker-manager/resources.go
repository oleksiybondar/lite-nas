package main

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	contract "lite-nas/shared/contracts/dockermanager"
)

const hostCgroupRoot = "/run/lite-nas-host-cgroup"

// collectContainerUsage attaches cgroup v2 samples to the matching active containers.
// One sampling interval serves the full inventory. Missing counters stay absent.
func collectContainerUsage(ctx context.Context, root string, containers []contract.Container) {
	active := make(map[string]*contract.Container)
	for i := range containers {
		item := &containers[i]
		if (item.State == "running" || item.State == "paused") && fullContainerID.MatchString(item.ID) {
			active[item.ID] = item
		}
	}
	if len(active) == 0 {
		return
	}

	type cpuSample struct {
		path   string
		usage  *contract.ContainerUsage
		at     time.Time
		micros uint64
	}
	var samples []cpuSample
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil || len(active) == 0 {
			return fs.SkipAll
		}
		if err != nil || !entry.IsDir() {
			return nil
		}
		id := entry.Name()
		if strings.HasPrefix(id, "docker-") && strings.HasSuffix(id, ".scope") {
			id = strings.TrimSuffix(strings.TrimPrefix(id, "docker-"), ".scope")
		}
		if !fullContainerID.MatchString(id) {
			return nil
		}
		if item := active[id]; item != nil {
			delete(active, id)
			usage := &contract.ContainerUsage{
				RAMBytes:  readCgroupCounter(path, "memory.current", ""),
				SwapBytes: readCgroupCounter(path, "memory.swap.current", ""),
			}
			if usage.RAMBytes != nil {
				// Match Docker's working-set display by excluding inactive file cache.
				cache := readCgroupCounter(path, "memory.stat", "inactive_file")
				if cache != nil && *cache < *usage.RAMBytes {
					*usage.RAMBytes -= *cache
				}
			}
			item.Usage = usage
			if cpu := readCgroupCounter(path, "cpu.stat", "usage_usec"); cpu != nil {
				samples = append(samples, cpuSample{path: path, usage: usage, at: time.Now(), micros: *cpu})
			}
		}
		// Nested cgroups belong to this container, so their counters are already included.
		return fs.SkipDir
	})
	if len(samples) == 0 {
		return
	}
	timer := time.NewTimer(250 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}
	for _, sample := range samples {
		if ctx.Err() != nil {
			return
		}
		cpu := readCgroupCounter(sample.path, "cpu.stat", "usage_usec")
		if cpu != nil && *cpu >= sample.micros {
			elapsed := time.Since(sample.at)
			percent := 100 * float64(*cpu-sample.micros) * float64(time.Microsecond) / float64(elapsed)
			sample.usage.CPUPercent = &percent
		}
	}
}

// readCgroupCounter reads a cgroup scalar or a named entry in a flat statistics file.
func readCgroupCounter(path, file, key string) *uint64 {
	data, err := os.ReadFile(filepath.Join(path, file))
	if err != nil {
		return nil
	}
	value := strings.TrimSpace(string(data))
	if key != "" {
		value = ""
		for _, line := range strings.Split(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 2 && fields[0] == key {
				value = fields[1]
				break
			}
		}
	}
	counter, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return nil
	}
	return &counter
}
