package workers

import "time"

// NewNonBlockingPollingTimerWorker delivers an initial tick and then only
// signals periodic polls when the collector is ready. Ticks never queue up
// behind a long-running collection.
func NewNonBlockingPollingTimerWorker(interval time.Duration) (TimerWorker, <-chan struct{}, error) {
	pollTicks := make(chan struct{})
	timerWorker, err := NewTimerWorker(TimerConfig{
		Interval:      interval,
		EmitOnStart:   true,
		SkipBusyTicks: true,
	}, pollTicks)
	if err != nil {
		return TimerWorker{}, nil, err
	}
	return timerWorker, pollTicks, nil
}

// NewPollingTimerWorker creates a timer worker configured for polling loops.
//
// The returned tick channel receives one empty struct per interval and emits
// one initial tick immediately on start.
func NewPollingTimerWorker(
	interval time.Duration,
	bufferSize int,
) (TimerWorker, <-chan struct{}, error) {
	pollTicks := make(chan struct{}, bufferSize)
	timerWorker, err := NewTimerWorker(
		TimerConfig{
			Interval:    interval,
			EmitOnStart: true,
		},
		pollTicks,
	)
	if err != nil {
		return TimerWorker{}, nil, err
	}

	return timerWorker, pollTicks, nil
}
