package checks

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// CanSudoExec reports whether one UID has an exact absolute command path in sudo policy.
func CanSudoExec(ctx context.Context, runner Runner, uid string, command string) (bool, error) {
	if err := ValidateSudoArguments(uid, command); err != nil {
		return false, err
	}
	identity, err := ResolveIdentityByUID(ctx, runner, uid)
	if err != nil {
		return false, err
	}

	username := identity.Username
	if err := ValidateIdentityOperand(username); err != nil {
		return false, err
	}

	// List as root so the query does not require the requested host executable
	// to be installed in the RBAC container.
	output, err := runner.Run(ctx, "sudo", "-n", "--", "/usr/bin/sudo", "-n", "-ll", "-U", username)
	if err == nil {
		return sudoListingAllowsExactCommand(string(output), command)
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return false, nil
	}

	return false, fmt.Errorf("sudo policy check failed: %w", err)
}

// sudoListingAllowsExactCommand accepts only exact command paths from detailed
// sudo output; unsupported command forms fail closed.
func sudoListingAllowsExactCommand(output string, requested string) (bool, error) {
	scanner := bufio.NewScanner(strings.NewReader(output))
	scanner.Buffer(make([]byte, 4096), 1024*1024)

	inEntry := false
	inCommands := false
	runAsRoot := false
	runAsRootGroup := true
	unsupportedOptions := false
	matched := false
	unsupportedCommand := false

	recordCommand := func(entry string) {
		if !runAsRoot || !runAsRootGroup {
			return
		}
		if unsupportedOptions {
			unsupportedCommand = true
			return
		}
		if !filepath.IsAbs(entry) || filepath.Clean(entry) != entry ||
			strings.ContainsAny(entry, "*?!") || strings.ContainsAny(entry, " \t,") {
			unsupportedCommand = true
			return
		}
		if entry == requested {
			matched = true
		}
	}

	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Sudoers entry:") {
			inEntry = true
			inCommands = false
			runAsRoot = false
			runAsRootGroup = true
			unsupportedOptions = false
			continue
		}
		if !inEntry {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "RunAsUsers:"):
			runAsRoot = sudoListIncludesRoot(strings.TrimSpace(strings.TrimPrefix(trimmed, "RunAsUsers:")))
		case strings.HasPrefix(trimmed, "RunAsGroups:"):
			runAsRootGroup = sudoListIncludesRoot(strings.TrimSpace(strings.TrimPrefix(trimmed, "RunAsGroups:")))
		case strings.HasPrefix(trimmed, "Options:"):
			options := strings.ToUpper(trimmed)
			unsupportedOptions = strings.Contains(options, "ROLE=") ||
				strings.Contains(options, "TYPE=") ||
				strings.Contains(options, "CHROOT=") ||
				strings.Contains(options, "CWD=")
		case strings.HasPrefix(trimmed, "Commands:"):
			inCommands = true
			entry := strings.TrimSpace(strings.TrimPrefix(trimmed, "Commands:"))
			if entry != "" {
				recordCommand(entry)
			}
		case inCommands && trimmed != "":
			recordCommand(trimmed)
		}
	}
	if err := scanner.Err(); err != nil {
		return false, fmt.Errorf("read sudo policy listing: %w", err)
	}
	return matched && !unsupportedCommand, nil
}

// sudoListIncludesRoot reports whether a sudo RunAs list permits root.
func sudoListIncludesRoot(value string) bool {
	includesRoot := false
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		if strings.HasPrefix(entry, "!") {
			return false
		}
		if entry == "ALL" || entry == "root" {
			includesRoot = true
		}
	}
	return includesRoot
}
