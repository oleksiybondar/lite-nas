package rules

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRulesSuccess(t *testing.T) {
	t.Parallel()

	path := writeRulesFile(t, `[
		{
			"event":"system.metrics.events.snapshot",
			"event_prefix":"syscpu",
			"field":"snapshot.cpu.totalUsagePct",
			"condition":">=",
			"values":90,
			"message":"cpu high",
			"category":"system.metrics.cpu.total",
			"severity":"warning",
			"priority":2,
			"source":"system-metrics"
		}
	]`)

	loadedRules, err := LoadRules([]string{path})
	if err != nil {
		t.Fatalf("LoadRules() error = %v", err)
	}
	if len(loadedRules) != 1 {
		t.Fatalf("len(loadedRules) = %d, want 1", len(loadedRules))
	}
}

func TestLoadRulesRejectsInvalidInValues(t *testing.T) {
	t.Parallel()

	path := writeRulesFile(t, `[
		{
			"event":"system.metrics.events.snapshot",
			"event_prefix":"syscpu",
			"field":"snapshot.cpu.totalUsagePct",
			"condition":"in",
			"values":90,
			"message":"cpu high",
			"category":"system.metrics.cpu.total",
			"severity":"warning",
			"priority":2,
			"source":"system-metrics"
		}
	]`)

	if _, err := LoadRules([]string{path}); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestLoadRulesRejectsNonNumericComparisonValue(t *testing.T) {
	t.Parallel()

	path := writeRulesFile(t, `[
		{
			"event":"system.metrics.events.snapshot",
			"event_prefix":"syscpu",
			"field":"snapshot.cpu.totalUsagePct",
			"condition":">=",
			"values":"90",
			"message":"cpu high",
			"category":"system.metrics.cpu.total",
			"severity":"warning",
			"priority":2,
			"source":"system-metrics"
		}
	]`)

	if _, err := LoadRules([]string{path}); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestLoadRulesAllowsStringEqualityValue(t *testing.T) {
	t.Parallel()

	path := writeRulesFile(t, `[
		{
			"event":"zfs.metrics.events.snapshot",
			"event_prefix":"zfsdeg",
			"field":"snapshot.Pools[].Health",
			"condition":"==",
			"values":"DEGRADED",
			"message":"pool degraded",
			"category":"zfs.metrics.pool.health",
			"severity":"warning",
			"priority":2,
			"source":"zfs-metrics"
		}
	]`)

	loadedRules, err := LoadRules([]string{path})
	if err != nil {
		t.Fatalf("LoadRules() error = %v", err)
	}
	if len(loadedRules) != 1 {
		t.Fatalf("len(loadedRules) = %d, want 1", len(loadedRules))
	}
}

func TestLoadRulesRejectsMissingFiles(t *testing.T) {
	t.Parallel()

	if _, err := LoadRules(nil); err == nil {
		t.Fatal("expected error for empty files input")
	}
}

// TestLoadRulesDiscoversDropin verifies a new JSON file needs no config edit.
func TestLoadRulesDiscoversDropin(t *testing.T) {
	path := writeRulesFile(t, `[{"event":"system.metrics.events.snapshot","event_prefix":"syscpu","field":"snapshot.cpu.totalUsagePct","condition":">=","values":90,"message":"cpu high","category":"system.metrics.cpu.total","severity":"warning","priority":2,"source":"system-metrics"}]`)
	loaded, err := LoadRules([]string{filepath.Dir(path)})
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != 1 {
		t.Fatalf("loaded %d rules, want 1", len(loaded))
	}
}

func writeRulesFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "rules.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	return path
}
