package workers

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"lite-nas/shared/metrics"
	sharedworkers "lite-nas/shared/workers"
)

// PollingWorker periodically reads procfs and emits process snapshots into an
// output channel.
type PollingWorker struct {
	procRoot            string
	ticks               <-chan struct{}
	output              chan<- metrics.ProcessMetricsSnapshot
	errors              chan<- error
	pageSize            uint64
	clockTicksPerSecond uint64
	now                 func() time.Time
}

// NewPollingWorker creates a PollingWorker with the dependencies required for
// periodic process snapshot collection.
func NewPollingWorker(
	procRoot string,
	ticks <-chan struct{},
	output chan<- metrics.ProcessMetricsSnapshot,
	errors chan<- error,
) PollingWorker {
	pageSize := os.Getpagesize()
	if pageSize < 0 {
		pageSize = 0
	}

	return PollingWorker{
		procRoot:            procRoot,
		ticks:               ticks,
		output:              output,
		errors:              errors,
		pageSize:            uint64(pageSize),
		clockTicksPerSecond: systemClockTicksPerSecond(),
		now:                 time.Now,
	}
}

// sharedWorker binds service collection to the common polling lifecycle.
func (w PollingWorker) sharedWorker() sharedworkers.PollingWorker[metrics.ProcessMetricsSnapshot] {
	return sharedworkers.NewPollingWorker(w.ticks, w.output, w.errors, func(_ context.Context) (metrics.ProcessMetricsSnapshot, error) { return w.poll() })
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

// poll reads procfs and composes one live process snapshot.
func (w PollingWorker) poll() (metrics.ProcessMetricsSnapshot, error) {
	bootTime, systemTotalCPUTicks := w.readSystemStat()

	procDir, err := os.Open(filepath.Clean(w.procRoot))
	if err != nil {
		return metrics.ProcessMetricsSnapshot{}, err
	}
	// The snapshot is sorted by numeric PID below, so skip directory sorting
	// and entry metadata here.
	names, err := procDir.Readdirnames(-1)
	if closeErr := procDir.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return metrics.ProcessMetricsSnapshot{}, err
	}

	processes := make([]metrics.ProcessMetric, 0, len(names))
	var scratch bytes.Buffer
	for _, name := range names {
		process, ok := w.collectProcess(name, bootTime, &scratch)
		if !ok {
			continue
		}
		processes = append(processes, process)
	}

	sort.Slice(processes, func(i int, j int) bool {
		return processes[i].PID < processes[j].PID
	})

	return metrics.ProcessMetricsSnapshot{
		Timestamp:           w.now(),
		Processes:           processes,
		SystemTotalCPUTicks: systemTotalCPUTicks,
	}, nil
}

// collectProcess attempts to collect one process entry and reports whether the
// PID should be included in the snapshot.
func (w PollingWorker) collectProcess(pidDirName string, bootTime *time.Time, scratch *bytes.Buffer) (metrics.ProcessMetric, bool) {
	pid, err := strconv.Atoi(pidDirName)
	if err != nil || pid <= 0 {
		return metrics.ProcessMetric{}, false
	}

	statSample, err := readProcessStat(w.procRoot+"/"+pidDirName+"/stat", scratch)
	if err != nil || statSample.PID != pid {
		return metrics.ProcessMetric{}, false
	}

	process := metrics.ProcessMetric{
		PID:     statSample.PID,
		PPID:    statSample.PPID,
		Name:    statSample.Name,
		State:   statSample.State,
		Threads: statSample.Threads,
		CPU: metrics.ProcessCPU{
			TotalTicks: statSample.UserTicks + statSample.SystemTicks,
		},
		Memory: metrics.ProcessMemory{
			RSSBytes: rssPagesToBytes(statSample.RSSPages, w.pageSize),
		},
	}

	process.StartTime = deriveStartTime(bootTime, statSample.StartTicks, w.clockTicksPerSecond)

	return process, true
}

// readSystemStat samples both optional fields from the same procfs read.
// An invalid boot timestamp must not discard a valid CPU counter or vice versa.
func (w PollingWorker) readSystemStat() (*time.Time, uint64) {
	data, err := os.ReadFile(filepath.Join(w.procRoot, "stat"))
	if err != nil {
		return nil, 0
	}
	content := string(data)
	boot, _ := parseBootTime(content)
	ticks, _ := parseSystemTotalCPUTicks(content)
	return boot, ticks
}

func parseBootTime(content string) (*time.Time, error) {
	for line := range strings.SplitSeq(content, "\n") {
		if !strings.HasPrefix(line, "btime ") {
			continue
		}

		seconds, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(line, "btime ")), 10, 64)
		if err != nil {
			return nil, err
		}

		boot := time.Unix(seconds, 0).UTC()
		return &boot, nil
	}

	return nil, errors.New("missing btime in /proc/stat")
}

// parseSystemTotalCPUTicks extracts the aggregate host CPU tick counter from
// the first cpu line in /proc/stat content.
func parseSystemTotalCPUTicks(content string) (uint64, error) {
	cpuLine, err := findSystemCPULine(content)
	if err != nil {
		return 0, err
	}

	return sumSystemCPULineFields(cpuLine)
}

// findSystemCPULine returns the aggregate cpu line from /proc/stat content.
func findSystemCPULine(content string) (string, error) {
	for line := range strings.SplitSeq(content, "\n") {
		if strings.HasPrefix(line, "cpu ") {
			return line, nil
		}
	}

	return "", errors.New("missing cpu totals in /proc/stat")
}

// sumSystemCPULineFields parses and sums the numeric counters on one aggregate
// cpu line from /proc/stat.
func sumSystemCPULineFields(cpuLine string) (uint64, error) {
	fields := strings.Fields(cpuLine)
	if len(fields) < 2 {
		return 0, errors.New("missing cpu counters in /proc/stat")
	}

	var total uint64
	for _, field := range fields[1:] {
		value, err := strconv.ParseUint(field, 10, 64)
		if err != nil {
			return 0, err
		}

		total += value
	}

	return total, nil
}

type processStatSample struct {
	PID         int
	Name        string
	State       string
	PPID        int
	UserTicks   uint64
	SystemTicks uint64
	StartTicks  uint64
	Threads     int
	RSSPages    int64
}

// readProcessStat parses a PID's required stat record using the poll's scratch buffer.
func readProcessStat(path string, scratch *bytes.Buffer) (processStatSample, error) {
	if err := readProcessFile(path, scratch); err != nil {
		return processStatSample{}, err
	}

	return parseProcessStat(bytes.TrimSpace(scratch.Bytes()))
}

func parseProcessStat(line []byte) (processStatSample, error) {
	var fields [22][]byte
	pid, name, n, err := splitProcessStatRecord(line, &fields)
	if err != nil {
		return processStatSample{}, err
	}

	sample, err := parseProcessStatFields(fields[:n])
	if err != nil {
		return processStatSample{}, err
	}

	sample.PID = pid
	// Only published text escapes the scratch buffer.
	sample.Name = string(name)
	return sample, nil
}

// splitProcessStatRecord separates the procfs stat prefix from the numeric fields.
func splitProcessStatRecord(line []byte, fields *[22][]byte) (int, []byte, int, error) {
	openIdx := bytes.IndexByte(line, '(')
	closeIdx := bytes.LastIndexByte(line, ')')
	if openIdx <= 0 || closeIdx <= openIdx || closeIdx+2 > len(line) {
		return 0, nil, 0, errors.New("invalid process stat format")
	}

	pid, err := strconv.Atoi(string(bytes.TrimSpace(line[:openIdx])))
	if err != nil {
		return 0, nil, 0, err
	}

	// Only fields through RSS are used. Avoid allocating for the unused tail.
	n := 0
	for field := range bytes.FieldsSeq(line[closeIdx+2:]) {
		fields[n] = field
		n++
		if n == len(fields) {
			break
		}
	}
	return pid, line[openIdx+1 : closeIdx], n, nil
}

// parseProcessStatFields parses the numeric procfs stat fields used by LiteNAS.
func parseProcessStatFields(fields [][]byte) (processStatSample, error) {
	if len(fields) < 22 {
		return processStatSample{}, errors.New("short process stat record")
	}

	cpuSample, err := parseProcessCPUFields(fields)
	if err != nil {
		return processStatSample{}, err
	}

	rssPages, err := parseInt64Field(fields, 21)
	if err != nil {
		return processStatSample{}, err
	}

	ppid, err := parseIntField(fields, 1)
	if err != nil {
		return processStatSample{}, err
	}

	threads, err := parseIntField(fields, 17)
	if err != nil {
		return processStatSample{}, err
	}

	return processStatSample{
		State:       string(fields[0]),
		PPID:        ppid,
		UserTicks:   cpuSample.userTicks,
		SystemTicks: cpuSample.systemTicks,
		StartTicks:  cpuSample.startTicks,
		Threads:     threads,
		RSSPages:    rssPages,
	}, nil
}

type processCPUSample struct {
	userTicks   uint64
	systemTicks uint64
	startTicks  uint64
}

// parseProcessCPUFields parses the CPU-related stat fields used by the snapshot.
func parseProcessCPUFields(fields [][]byte) (processCPUSample, error) {
	userTicks, err := parseUint64Field(fields, 11)
	if err != nil {
		return processCPUSample{}, err
	}

	systemTicks, err := parseUint64Field(fields, 12)
	if err != nil {
		return processCPUSample{}, err
	}

	startTicks, err := parseUint64Field(fields, 19)
	if err != nil {
		return processCPUSample{}, err
	}

	return processCPUSample{
		userTicks:   userTicks,
		systemTicks: systemTicks,
		startTicks:  startTicks,
	}, nil
}

// readProcessFile reads one procfs file into storage reused throughout a poll.
func readProcessFile(path string, scratch *bytes.Buffer) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	scratch.Reset()
	_, err = scratch.ReadFrom(file)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

func deriveStartTime(bootTime *time.Time, startTicks uint64, hz uint64) *time.Time {
	if bootTime == nil || hz == 0 {
		return nil
	}

	secondsUint := startTicks / hz
	if secondsUint > math.MaxInt64 {
		return nil
	}

	nanosecondsUint := (startTicks % hz) * uint64(time.Second) / hz
	if nanosecondsUint > math.MaxInt64 {
		return nil
	}

	seconds := int64(secondsUint)
	nanoseconds := int64(nanosecondsUint)
	start := bootTime.Add(time.Duration(seconds)*time.Second + time.Duration(nanoseconds))
	return &start
}

// rssPagesToBytes converts resident pages to bytes while clamping negative values.
func rssPagesToBytes(rssPages int64, pageSize uint64) uint64 {
	if rssPages <= 0 {
		return 0
	}

	return uint64(rssPages) * pageSize
}

// parseIntField parses one indexed decimal field from a procfs record.
func parseIntField(fields [][]byte, idx int) (int, error) {
	return strconv.Atoi(string(fields[idx]))
}

// parseUint64Field parses one indexed unsigned decimal field from a procfs record.
func parseUint64Field(fields [][]byte, idx int) (uint64, error) {
	return strconv.ParseUint(string(fields[idx]), 10, 64)
}

// parseInt64Field parses one indexed signed decimal field from a procfs record.
func parseInt64Field(fields [][]byte, idx int) (int64, error) {
	return strconv.ParseInt(string(fields[idx]), 10, 64)
}

func systemClockTicksPerSecond() uint64 {
	// Procfs CPU counters use Linux USER_HZ units. LiteNAS keeps that raw
	// representation stable in the snapshot contract and only needs a consistent
	// tick baseline when deriving optional start_time values.
	return 100
}
