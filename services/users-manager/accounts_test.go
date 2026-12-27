package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contract "lite-nas/shared/contracts/usersmanager"
)

// TestRunAccountCommandIncludesStderr keeps the host tool's failure reason observable.
func TestRunAccountCommandIncludesStderr(t *testing.T) {
	executable, err := exec.LookPath("ls")
	if err != nil {
		t.Fatal(err)
	}
	missingPath := filepath.Join(t.TempDir(), "missing")

	err = runAccountCommand(t.Context(), executable, missingPath)

	if err == nil || !strings.Contains(err.Error(), missingPath) {
		t.Fatalf("error = %v, want command diagnostic containing %q", err, missingPath)
	}
}

// testAccounts prepares a local host-file view and records executable arguments.
func testAccounts(t *testing.T) (accountManager, *[][]string) {
	t.Helper()
	dir := t.TempDir()
	files := accountFiles{passwd: filepath.Join(dir, "passwd"), group: filepath.Join(dir, "group"), loginDef: filepath.Join(dir, "login.defs")}
	for path, contents := range map[string]string{
		files.passwd:   "root:x:0:0:root:/root:/bin/bash\nalice:x:1001:1001:Alice:/home/alice:/bin/bash\n",
		files.group:    "root:x:0:\nalice:x:1001:\nlite-nas-operator:x:990:alice\nlite-nas-security:x:991:\nadmin:x:992:\nsudo:x:27:\n",
		files.loginDef: "UID_MIN 1000\nUID_MAX 60000\n",
	} {
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commands := [][]string{}
	return accountManager{files: files, run: func(_ context.Context, name string, args ...string) error {
		commands = append(commands, append([]string{name}, args...))
		return nil
	}, set: func(_, _, _ string) error { return nil }}, &commands
}

// TestInventorySeparatesSystemAccounts checks classification against host UID_MIN.
func TestInventorySeparatesSystemAccounts(t *testing.T) {
	manager, _ := testAccounts(t)
	inventory, err := manager.inventory()
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Users) != 2 || !inventory.Users[0].System || inventory.Users[1].System {
		t.Fatalf("users = %#v", inventory.Users)
	}
}

// TestInventoryProtectsNobodyUID checks the high reserved UID cannot be mutated.
func TestInventoryProtectsNobodyUID(t *testing.T) {
	manager, _ := testAccounts(t)
	if err := os.WriteFile(manager.files.passwd, []byte("root:x:0:0:root:/root:/bin/bash\nnobody:x:65534:65534::/nonexistent:/usr/sbin/nologin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	inventory, err := manager.inventory()
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Users) != 2 || !inventory.Users[1].System {
		t.Fatalf("users = %#v", inventory.Users)
	}
}

// TestCreatePresetUsesValidatedFixedCommand verifies the administrator role preset.
func TestCreatePresetUsesValidatedFixedCommand(t *testing.T) {
	manager, commands := testAccounts(t)
	err := manager.create(t.Context(), contract.CreateRequest{Name: "bob", FullName: "Bob Smith", Preset: "admin", Password: "StrongPass1!"})
	if err != nil {
		t.Fatal(err)
	}
	if len(*commands) != 1 || !slices.Contains((*commands)[0], "--groups=lite-nas-operator,admin,sudo") {
		t.Fatalf("commands = %#v", *commands)
	}
}

// TestCreateRejectsOptionShapedUsernames checks command operand validation.
func TestCreateRejectsOptionShapedUsernames(t *testing.T) {
	manager, commands := testAccounts(t)
	if err := manager.create(t.Context(), contract.CreateRequest{Name: "--root", Preset: "user", Password: "StrongPass1!"}); err == nil || len(*commands) != 0 {
		t.Fatalf("invalid account reached command runner: %#v", *commands)
	}
}

// TestRemoveRejectsSystemAccounts protects host service identities.
func TestRemoveRejectsSystemAccounts(t *testing.T) {
	manager, commands := testAccounts(t)
	if err := manager.remove(t.Context(), "root"); err == nil || len(*commands) != 0 {
		t.Fatalf("root removal reached command runner: %#v", *commands)
	}
}

// TestGroupsRejectUnknownGroup prevents usermod from creating hidden memberships.
func TestGroupsRejectUnknownGroup(t *testing.T) {
	manager, commands := testAccounts(t)
	if err := manager.replaceGroups(t.Context(), "alice", []string{"missing"}); err == nil || len(*commands) != 0 {
		t.Fatalf("unknown group reached command runner: %#v", *commands)
	}
}

// TestGroupsAllowEmptyList permits deliberate removal of supplementary roles.
func TestGroupsAllowEmptyList(t *testing.T) {
	manager, commands := testAccounts(t)
	if err := manager.replaceGroups(t.Context(), "alice", nil); err != nil {
		t.Fatal(err)
	}
	if len(*commands) != 1 || !strings.Contains(strings.Join((*commands)[0], " "), "--groups=") {
		t.Fatalf("commands = %#v", *commands)
	}
}
