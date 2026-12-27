package fsm

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// DueInput identifies a keyed timeout to feed through Apply like any other
// input. Callers normally enumerate these on ticks from workers.TimerWorker.
type DueInput[I comparable] struct {
	Key   string
	Input I
}

// Deadline derives the next timeout input solely from the current instance.
type Deadline[S comparable, I comparable, D any] func(Instance[S, D]) (time.Time, I, bool)

// MemoryStore holds bounded volatile instances. State is lost on restart;
// callers with durable incident or command requirements need another store.
// Effect intents returned from Apply must be accounted for by the caller.
type MemoryStore[S comparable, I comparable, D any, E any] struct {
	mu       sync.RWMutex
	entries  map[string]*memoryEntry[S, D]
	machine  *Machine[S, I, D, E]
	newData  func(string) D
	clock    func() time.Time
	deadline Deadline[S, I, D]
	maxKeys  int
	maxIdle  time.Duration

	// Conservative lower bounds: moving an entry later can leave an earlier
	// bound behind, but cannot hide a due entry. Sweeps rebuild the bounds.
	// scheduleMu serializes updates by holders of mu.RLock.
	scheduleMu   sync.Mutex
	nextDeadline scheduleBound
	nextIdle     scheduleBound
}

// scheduleBound tracks an earliest possible time, including a zero deadline.
type scheduleBound struct {
	at  time.Time
	set bool
}

type memoryEntry[S comparable, D any] struct {
	mu       sync.Mutex
	instance Instance[S, D]
	lastUsed time.Time
}

// NewMemoryStore requires explicit capacity and idle expiry. The clock is
// injectable so timeout boundaries can be tested without sleeping.
func NewMemoryStore[S comparable, I comparable, D any, E any](
	machine *Machine[S, I, D, E], maxKeys int, maxIdle time.Duration,
	newData func(string) D, clock func() time.Time, deadline Deadline[S, I, D],
) (*MemoryStore[S, I, D, E], error) {
	if machine == nil || maxKeys < 1 || maxIdle <= 0 || newData == nil || clock == nil {
		return nil, errors.New("fsm memory store requires machine, capacity, idle expiry, data factory and clock")
	}
	return &MemoryStore[S, I, D, E]{
		entries: make(map[string]*memoryEntry[S, D]), machine: machine,
		maxKeys: maxKeys, maxIdle: maxIdle, newData: newData, clock: clock, deadline: deadline,
	}, nil
}

// Apply serializes one key's transition, but independent keys may advance
// concurrently. An empty key is rejected to prevent accidental collisions.
func (s *MemoryStore[S, I, D, E]) Apply(ctx context.Context, key string, input I) (Result[S, I, D, E], error) {
	return s.ApplyWith(ctx, key, input, nil)
}

// ApplyWith adds validated observation data under the same key lock used for
// transition evaluation. The prepare function must not perform side effects;
// its data is committed only if Step succeeds.
func (s *MemoryStore[S, I, D, E]) ApplyWith(ctx context.Context, key string, input I, prepare func(D) D) (Result[S, I, D, E], error) {
	var empty Result[S, I, D, E]
	if key == "" {
		return empty, errors.New("fsm instance key is required")
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	var entry *memoryEntry[S, D]
	for {
		var err error
		entry, err = s.getOrCreate(key)
		if err != nil {
			return empty, err
		}
		s.mu.RLock()
		if s.entries[key] == entry {
			break
		}
		s.mu.RUnlock()
	}
	defer s.mu.RUnlock()
	entry.mu.Lock()
	defer entry.mu.Unlock()
	current := entry.instance
	if prepare != nil {
		current.Data = prepare(current.Data)
	}
	result, err := s.machine.Step(ctx, current, input)
	if err != nil {
		return result, fmt.Errorf("fsm instance %q: %w", key, err)
	}
	entry.instance = result.Next
	entry.lastUsed = s.clock()
	s.noteSchedule(entry)
	return result, nil
}

// ResetKey clears one existing volatile instance without creating a new one.
// It serializes with ApplyWith for the same key and never emits effects.
func (s *MemoryStore[S, I, D, E]) ResetKey(ctx context.Context, key string) (bool, error) {
	if key == "" {
		return false, errors.New("fsm instance key is required")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry := s.entries[key]
	if entry == nil {
		return false, nil
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	entry.instance = s.machine.Initial(s.newData(key))
	entry.lastUsed = s.clock()
	s.noteSchedule(entry)
	return true, nil
}

// Due enumerates timeout inputs for instances whose deadlines are at or
// before the injected clock. It does not alter state: callers pass each item
// to Apply, which re-evaluates the transition under that key's lock.
func (s *MemoryStore[S, I, D, E]) Due() []DueInput[I] {
	if s.deadline == nil {
		return nil
	}
	now := s.clock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.nextDeadline.set || now.Before(s.nextDeadline.at) {
		return nil
	}
	s.nextDeadline = scheduleBound{}
	var due []DueInput[I]
	for key, entry := range s.entries {
		deadline, input, exists := s.deadline(entry.instance)
		if !exists {
			continue
		}
		s.nextDeadline.note(deadline)
		if !now.Before(deadline) {
			due = append(due, DueInput[I]{Key: key, Input: input})
		}
	}
	return due
}

// ExpireIdle removes inactive instances to release cardinality capacity.
// Callers must ensure expired instances have no unhandled external effects.
func (s *MemoryStore[S, I, D, E]) ExpireIdle() int {
	now := s.clock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.nextIdle.set || now.Before(s.nextIdle.at) {
		return 0
	}
	s.nextIdle = scheduleBound{}
	removed := 0
	for key, entry := range s.entries {
		expires := entry.lastUsed.Add(s.maxIdle)
		if !now.Before(expires) {
			delete(s.entries, key)
			removed++
		} else {
			s.nextIdle.note(expires)
		}
	}
	return removed
}

func (s *MemoryStore[S, I, D, E]) getOrCreate(key string) (*memoryEntry[S, D], error) {
	s.mu.RLock()
	entry := s.entries[key]
	s.mu.RUnlock()
	if entry != nil {
		return entry, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry = s.entries[key]; entry != nil {
		return entry, nil
	}
	if len(s.entries) >= s.maxKeys {
		return nil, fmt.Errorf("fsm instance capacity %d reached", s.maxKeys)
	}
	entry = &memoryEntry[S, D]{instance: s.machine.Initial(s.newData(key)), lastUsed: s.clock()}
	s.entries[key] = entry
	s.noteSchedule(entry)
	return entry, nil
}

// noteSchedule records earlier times while the caller owns the entry and holds mu.
func (s *MemoryStore[S, I, D, E]) noteSchedule(entry *memoryEntry[S, D]) {
	var deadline time.Time
	var exists bool
	if s.deadline != nil {
		deadline, _, exists = s.deadline(entry.instance)
	}
	s.scheduleMu.Lock()
	defer s.scheduleMu.Unlock()
	s.nextIdle.note(entry.lastUsed.Add(s.maxIdle))
	if exists {
		s.nextDeadline.note(deadline)
	}
}

// note lowers the bound if at precedes the earliest known time.
func (bound *scheduleBound) note(at time.Time) {
	if !bound.set || at.Before(bound.at) {
		bound.at = at
		bound.set = true
	}
}
