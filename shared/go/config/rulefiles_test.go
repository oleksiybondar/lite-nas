package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"lite-nas/shared/config"
)

// TestRuleFilesLoadsCommonFirst verifies deterministic startup order for drop-ins.
func TestRuleFilesLoadsCommonFirst(t *testing.T) {
	directory := t.TempDir()
	for _, name := range []string{"z.json", "common.json", "a.json", "ignored.txt"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	files, err := config.RuleFiles(directory)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(directory, "common.json"), filepath.Join(directory, "a.json"), filepath.Join(directory, "z.json")}
	if !reflect.DeepEqual(files, want) {
		t.Fatalf("files = %v, want %v", files, want)
	}
}

// TestRuleFilesRejectsSymlink prevents loading rule data outside the drop-in directory.
func TestRuleFilesRejectsSymlink(t *testing.T) {
	directory := t.TempDir()
	if err := os.Symlink(filepath.Join(directory, "missing"), filepath.Join(directory, "linked.json")); err != nil {
		t.Fatal(err)
	}
	if _, err := config.RuleFiles(directory); err == nil {
		t.Fatal("symlinked rule drop-in accepted")
	}
}
