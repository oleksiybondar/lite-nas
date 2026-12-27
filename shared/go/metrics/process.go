package metrics

import "time"

// ProcessMetricsSnapshot is the top-level live process metrics snapshot payload.
type ProcessMetricsSnapshot struct {
	// Timestamp is the time at which the snapshot was collected.
	Timestamp time.Time `json:"timestamp"`

	// Processes contains one entry per process that could be collected during
	// the snapshot cycle.
	Processes []ProcessMetric `json:"processes"`

	// SystemTotalCPUTicks stores the cumulative host CPU tick counter used to
	// derive per-process CPU percentages between consecutive snapshots.
	//
	// This field is internal to the metrics pipeline and is not exposed through
	// transport payloads.
	SystemTotalCPUTicks uint64 `json:"-"`
}

// ProcessMetric represents one Linux process snapshot collected from procfs.
type ProcessMetric struct {
	// PID stores the process identifier.
	PID int `json:"pid"`

	// PPID stores the parent process identifier.
	PPID int `json:"ppid"`

	// Name stores the kernel process name from /proc/[pid]/stat.
	Name string `json:"name"`

	// State stores the raw single-letter Linux process state.
	State string `json:"state"`

	// CPU stores process CPU usage.
	CPU ProcessCPU `json:"cpu"`

	// Memory stores process resident memory usage.
	Memory ProcessMemory `json:"memory"`

	// Threads stores the current thread count.
	Threads int `json:"threads"`

	// StartTime stores the process start time when it can be derived from
	// procfs and the system boot time.
	StartTime *time.Time `json:"start_time,omitempty"`
}

// ProcessCPU stores published CPU usage and the internal counter used to derive it.
type ProcessCPU struct {
	// TotalTicks stores cumulative user and system ticks for delta calculation.
	TotalTicks uint64 `json:"-"`

	// CPUPct stores the computed share of total host CPU capacity used by the
	// process between the previous and current snapshots.
	CPUPct float64 `json:"cpu_pct"`
}

// ProcessMemory stores resident process memory in bytes.
type ProcessMemory struct {
	// RSSBytes stores resident memory in bytes.
	RSSBytes uint64 `json:"rss_bytes"`
}
