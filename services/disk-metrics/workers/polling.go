package workers

import (
	"context"
	"sort"
	"strings"
	"time"

	"lite-nas/shared/metrics"
	sharedworkers "lite-nas/shared/workers"
)

// PollingWorker periodically reads host disk metric sources and emits disk
// snapshots into an output channel.
type PollingWorker struct {
	sysBlockPath      string
	procDiskStatsPath string
	procSelfMountInfo string
	procMountsPath    string
	hostPrefix        string
	ticks             <-chan struct{}
	output            chan<- metrics.DiskMetricsSnapshot
	errors            chan<- error
	statFS            statFSFunc
}

// NewPollingWorker creates a PollingWorker with the dependencies required for
// periodic disk snapshot collection.
func NewPollingWorker(
	sysBlockPath string,
	procDiskStatsPath string,
	procSelfMountInfo string,
	procMountsPath string,
	hostPrefix string,
	ticks <-chan struct{},
	output chan<- metrics.DiskMetricsSnapshot,
	errors chan<- error,
) PollingWorker {
	return newPollingWorkerWithDependencies(
		sysBlockPath,
		procDiskStatsPath,
		procSelfMountInfo,
		procMountsPath,
		hostPrefix,
		ticks,
		output,
		errors,
		readMountUsage,
	)
}

// newPollingWorkerWithDependencies creates a PollingWorker with injected
// helpers for deterministic unit testing.
func newPollingWorkerWithDependencies(
	sysBlockPath string,
	procDiskStatsPath string,
	procSelfMountInfo string,
	procMountsPath string,
	hostPrefix string,
	ticks <-chan struct{},
	output chan<- metrics.DiskMetricsSnapshot,
	errors chan<- error,
	statFS statFSFunc,
) PollingWorker {
	return PollingWorker{
		sysBlockPath:      sysBlockPath,
		procDiskStatsPath: procDiskStatsPath,
		procSelfMountInfo: procSelfMountInfo,
		procMountsPath:    procMountsPath,
		hostPrefix:        hostPrefix,
		ticks:             ticks,
		output:            output,
		errors:            errors,
		statFS:            statFS,
	}
}

// sharedWorker binds service collection to the common polling lifecycle.
func (w PollingWorker) sharedWorker() sharedworkers.PollingWorker[metrics.DiskMetricsSnapshot] {
	return sharedworkers.NewPollingWorker(w.ticks, w.output, w.errors, func(_ context.Context) (metrics.DiskMetricsSnapshot, error) { return w.poll() })
}

// Start launches the polling worker in a separate goroutine.
func (w PollingWorker) Start(ctx context.Context) {
	w.sharedWorker().Start(ctx)
}

// waitNextPoll blocks until the next tick, cancellation, or channel closure.
func (w PollingWorker) waitNextPoll(ctx context.Context) bool {
	return w.sharedWorker().WaitNextPoll(ctx)
}

// pollAndSend runs one service collection cycle and forwards its result.
func (w PollingWorker) pollAndSend(ctx context.Context) {
	w.sharedWorker().PollAndSend(ctx)
}

// emitError forwards one collection error when the receiver is ready.
func (w PollingWorker) emitError(ctx context.Context, err error) {
	w.sharedWorker().EmitError(ctx, err)
}

// poll reads all disk sources required for one snapshot cycle.
func (w PollingWorker) poll() (metrics.DiskMetricsSnapshot, error) {
	ioCounters, err := parseDiskStatsFile(w.procDiskStatsPath)
	if err != nil {
		return metrics.DiskMetricsSnapshot{}, err
	}

	deviceCollection, err := collectDeviceSnapshots(w.sysBlockPath, ioCounters)
	if err != nil {
		return metrics.DiskMetricsSnapshot{}, err
	}

	mountEntries, err := collectMountEntries(w.procSelfMountInfo, w.procMountsPath)
	if err != nil {
		return metrics.DiskMetricsSnapshot{}, err
	}

	mounts, filesystems := buildMountSnapshots(mountEntries, deviceCollection, w.statFS, w.hostPrefix)

	return metrics.DiskMetricsSnapshot{
		Timestamp:   time.Now(),
		Devices:     deviceCollection.devices,
		Filesystems: filesystems,
		Mounts:      mounts,
	}, nil
}

// deviceCollection stores device snapshots together with lookup indexes used
// during mount-to-device linking.
type deviceCollection struct {
	devices      []metrics.DiskDeviceSnapshot
	byDevNumbers map[deviceNumbers]int
}

// deviceNumbers identifies a block device by its kernel major and minor numbers.
type deviceNumbers struct {
	major uint64
	minor uint64
}

// collectDeviceSnapshots reads sysfs block devices and returns snapshot DTOs
// plus helper indexes for later mount linking.
func collectDeviceSnapshots(
	sysBlockPath string,
	ioCounters map[string]metrics.DiskDeviceIOCounters,
) (deviceCollection, error) {
	baseNodes, err := listBaseBlockNodes(sysBlockPath)
	if err != nil {
		return deviceCollection{}, err
	}

	collection := deviceCollection{
		devices: make([]metrics.DiskDeviceSnapshot, 0, len(baseNodes)),
	}

	for _, baseNode := range baseNodes {
		if err := appendBaseDeviceSnapshots(&collection, sysBlockPath, baseNode, ioCounters); err != nil {
			return deviceCollection{}, err
		}
	}

	sort.Slice(collection.devices, func(i int, j int) bool {
		return collection.devices[i].Node < collection.devices[j].Node
	})

	collection.byDevNumbers = indexDevices(collection.devices)
	return collection, nil
}

// appendBaseDeviceSnapshots appends one base device plus any discovered partitions.
func appendBaseDeviceSnapshots(
	collection *deviceCollection,
	sysBlockPath string,
	baseNode string,
	ioCounters map[string]metrics.DiskDeviceIOCounters,
) error {
	basePath := joinPath(sysBlockPath, baseNode)
	baseSnapshot, err := readBlockDeviceSnapshot(basePath, baseNode, nil, ioCounters[baseNode])
	if err != nil {
		return err
	}

	partitions, err := listPartitionNodes(basePath)
	if err != nil {
		return err
	}

	baseSnapshot.Partitions = append(baseSnapshot.Partitions, partitions...)
	collection.devices = append(collection.devices, baseSnapshot)

	return appendPartitionSnapshots(collection, basePath, baseSnapshot.Node, partitions, ioCounters)
}

// appendPartitionSnapshots appends child partition snapshots for one base device.
func appendPartitionSnapshots(
	collection *deviceCollection,
	basePath string,
	parentNode string,
	partitions []string,
	ioCounters map[string]metrics.DiskDeviceIOCounters,
) error {
	for _, partitionNode := range partitions {
		partitionPath := joinPath(basePath, partitionNode)
		partitionSnapshot, err := readBlockDeviceSnapshot(
			partitionPath,
			partitionNode,
			&parentNode,
			ioCounters[partitionNode],
		)
		if err != nil {
			return err
		}

		collection.devices = append(collection.devices, partitionSnapshot)
	}

	return nil
}

// indexDevices builds the major/minor lookup once, after device order is final.
func indexDevices(devices []metrics.DiskDeviceSnapshot) map[deviceNumbers]int {
	index := make(map[deviceNumbers]int, len(devices))
	for i, device := range devices {
		index[deviceNumbers{major: device.Major, minor: device.Minor}] = i
	}
	return index
}

// buildMountSnapshots converts parsed mount entries into snapshot DTOs and
// derives filesystem summaries from them.
func buildMountSnapshots(
	entries []mountEntry,
	collection deviceCollection,
	statFS statFSFunc,
	hostPrefix string,
) (map[string]metrics.DiskMountSnapshot, map[string]metrics.DiskFilesystemSummary) {
	mounts := make(map[string]metrics.DiskMountSnapshot, len(entries))
	filesystems := make(map[string]metrics.DiskFilesystemSummary)
	deviceNodes := make(map[string]*string)

	for _, entry := range entries {
		var deviceNode *string
		if strings.HasPrefix(entry.Source, "/dev/") {
			var resolved bool
			deviceNode, resolved = deviceNodes[entry.Source]
			if !resolved {
				deviceNode = resolveSourceDeviceNodeUnder(entry.Source, hostPrefix)
				deviceNodes[entry.Source] = deviceNode
			}
		}
		snapshot := metrics.DiskMountSnapshot{
			Mountpoint:   entry.MountPoint,
			Source:       entry.Source,
			Filesystem:   entry.Filesystem,
			Device:       deviceNode,
			ReadOnly:     entry.ReadOnly,
			Remote:       isRemoteFilesystem(entry.Filesystem),
			MemoryBacked: isMemoryFilesystem(entry.Filesystem),
		}

		if usage, err := statFS(hostPath(hostPrefix, entry.MountPoint)); err == nil {
			snapshot.TotalBytes = uint64Pointer(usage.TotalBytes)
			snapshot.UsedBytes = uint64Pointer(usage.UsedBytes)
			snapshot.FreeBytes = uint64Pointer(usage.FreeBytes)
			snapshot.AvailableBytes = uint64Pointer(usage.AvailableBytes)
			snapshot.UsedPercent = float64Pointer(usage.UsedPercent)
		}

		mounts[entry.MountPoint] = snapshot

		filesystemSummary := filesystems[entry.Filesystem]
		if filesystemSummary.MountCount == 0 {
			filesystemSummary.Type = classifyFilesystemCategory(entry.Filesystem)
		}
		filesystemSummary.MountCount++
		filesystems[entry.Filesystem] = filesystemSummary

		if index, ok := collection.byDevNumbers[deviceNumbers{major: entry.Major, minor: entry.Minor}]; ok {
			device := &collection.devices[index]
			device.Mounts = append(device.Mounts, entry.MountPoint)
		}
	}

	for i := range collection.devices {
		sort.Strings(collection.devices[i].Mounts)
	}

	return mounts, filesystems
}
