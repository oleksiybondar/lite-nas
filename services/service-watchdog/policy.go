package main

import (
	"time"

	"lite-nas/shared/systemd"
)

// unitProgress tracks only Watchdog's own attempts; the systemd restart count
// remains a separate property in each observation.
type unitProgress struct {
	NextAttempt             time.Time
	Attempts                int
	Recovering              bool
	StateIncident           bool
	StateEventID            string
	StateOccurrences        int
	StateMatchingSince      time.Time
	EnablementIncident      bool
	EnablementEventID       string
	EnablementOccurrences   int
	EnablementMatchingSince time.Time
}

// stateMatchesDesired reports whether a factual active state satisfies the
// configured runtime target.
func stateMatchesDesired(unit protectedUnit, observed systemd.UnitState) bool {
	switch unit.ExpectedState {
	case "running":
		return observed.ActiveState == "active"
	case "stopped":
		return observed.ActiveState == "inactive"
	default:
		return false
	}
}

// correctiveAction selects a fixed service-management verb for a mismatch.
// Transitions already moving toward the desired state are allowed to finish.
func correctiveAction(unit protectedUnit, observed systemd.UnitState) string {
	if stateMatchesDesired(unit, observed) {
		return ""
	}
	if unit.ExpectedState == "running" {
		if observed.ActiveState == "activating" || observed.SubState == "auto-restart" {
			return ""
		}
		return "start"
	}
	if unit.ExpectedState == "stopped" {
		if observed.ActiveState == "deactivating" {
			return ""
		}
		return "stop"
	}
	return ""
}

// shouldAttempt starts corrective action immediately when a target is
// mismatched, then applies the configured retry backoff and attempt limit.
func shouldAttempt(now time.Time, cfg watchdogConfig, unit protectedUnit, observed systemd.UnitState, progress unitProgress) bool {
	if !unit.Recover || progress.Recovering || correctiveAction(unit, observed) == "" {
		return false
	}
	if progress.Attempts >= cfg.MaxAttempts {
		return false
	}
	return progress.NextAttempt.IsZero() || !now.Before(progress.NextAttempt)
}

// nextBackoff applies capped exponential delay after a Watchdog attempt.
func nextBackoff(base time.Duration, attempts int) time.Duration {
	if attempts < 1 {
		return base
	}
	shift := min(attempts-1, 9)
	return base * time.Duration(1<<shift)
}
