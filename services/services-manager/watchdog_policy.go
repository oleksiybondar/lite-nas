package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	sharedconfig "lite-nas/shared/config"
	momentscontract "lite-nas/shared/contracts/moments"
	contract "lite-nas/shared/contracts/servicesmanager"
	"lite-nas/shared/fileio"
	"lite-nas/shared/systemd"
)

// watchdogUnit is restarted after a successful policy replacement.
const watchdogUnit = "lite-nas-service-watchdog.service"

// watchdogPolicyTarget stores Watchdog-only criticality beside the public target fields.
type watchdogPolicyTarget struct {
	Unit               string
	ExpectedState      string
	ExpectedEnablement string
	Recover            bool
	Critical           bool
}

// readWatchdogTargets reads and validates the persisted Watchdog target policy.
func readWatchdogTargets(path string) ([]contract.WatchdogTarget, error) {
	policy, err := loadWatchdogPolicy(path)
	if err != nil {
		return nil, err
	}
	targets := make([]contract.WatchdogTarget, 0, len(policy))
	for _, target := range policy {
		targets = append(targets, contract.WatchdogTarget{
			Unit: target.Unit, DesiredState: target.ExpectedState,
			ExpectedEnablement: target.ExpectedEnablement, Recover: target.Recover,
		})
	}
	return targets, nil
}

// loadWatchdogPolicy parses the dedicated INI policy file used by both services.
func loadWatchdogPolicy(path string) ([]watchdogPolicyTarget, error) {
	reader, err := fileio.NewFileReader(path)
	if err != nil {
		return nil, fmt.Errorf("open Watchdog policy: %w", err)
	}
	file, err := sharedconfig.LoadINI(reader)
	if err != nil {
		return nil, fmt.Errorf("read Watchdog policy: %w", err)
	}
	section, err := file.GetSection("watchdog")
	if err != nil {
		return nil, fmt.Errorf("Watchdog policy has no [watchdog] section")
	}
	names := strings.TrimSpace(section.Key("units").String())
	if names == "" {
		return []watchdogPolicyTarget{}, nil
	}
	policy := make([]watchdogPolicyTarget, 0, len(strings.Split(names, ",")))
	seen := make(map[string]struct{})
	for _, value := range strings.Split(names, ",") {
		name := strings.TrimSpace(value)
		if momentscontract.IsWatchdogExcluded(name) {
			continue
		}
		if !systemd.ValidUnitName(name) {
			return nil, fmt.Errorf("invalid Watchdog policy unit %q", name)
		}
		if _, exists := seen[name]; exists {
			return nil, fmt.Errorf("duplicate Watchdog policy unit %q", name)
		}
		seen[name] = struct{}{}
		unitSection, err := file.GetSection("unit." + name)
		if err != nil {
			return nil, fmt.Errorf("missing Watchdog policy section for %s", name)
		}
		expectedState := strings.TrimSpace(unitSection.Key("expected_state").MustString("running"))
		if expectedState != "running" && expectedState != "stopped" {
			return nil, fmt.Errorf("invalid expected state for %s", name)
		}
		enablement := strings.TrimSpace(unitSection.Key("expected_enablement").String())
		if enablement != "" && !systemd.ValidEnablementState(enablement) {
			return nil, fmt.Errorf("invalid expected enablement for %s", name)
		}
		recover, err := strconv.ParseBool(strings.TrimSpace(unitSection.Key("recover").String()))
		if err != nil {
			return nil, fmt.Errorf("invalid recover policy for %s", name)
		}
		critical, err := strconv.ParseBool(strings.TrimSpace(unitSection.Key("critical").String()))
		if err != nil {
			return nil, fmt.Errorf("invalid critical policy for %s", name)
		}
		policy = append(policy, watchdogPolicyTarget{
			Unit: name, ExpectedState: expectedState, ExpectedEnablement: enablement,
			Recover: recover, Critical: critical,
		})
		if len(policy) > 32 {
			return nil, errors.New("too many Watchdog targets")
		}
	}
	return policy, nil
}

// updateWatchdogTargets atomically replaces policy, restarts Watchdog, and restores it on failure.
func (m *manager) updateWatchdogTargets(ctx context.Context, targets []contract.WatchdogTarget) error {
	previous, err := os.ReadFile(m.policyPath)
	if err != nil {
		return fmt.Errorf("read existing Watchdog policy: %w", err)
	}
	current, err := loadWatchdogPolicy(m.policyPath)
	if err != nil {
		return err
	}
	criticalByUnit := make(map[string]bool, len(current))
	for _, target := range current {
		criticalByUnit[target.Unit] = target.Critical
	}
	contents, err := renderWatchdogPolicy(targets, criticalByUnit)
	if err != nil {
		return err
	}
	if err := atomicWriteWatchdogPolicy(m.policyPath, contents); err != nil {
		rollbackErr := atomicWriteWatchdogPolicy(m.policyPath, previous)
		if rollbackErr != nil {
			return errors.Join(
				fmt.Errorf("persist Watchdog policy: %w", err),
				fmt.Errorf("restore previous Watchdog policy: %w", rollbackErr),
			)
		}
		return fmt.Errorf("persist Watchdog policy: %w", err)
	}
	_, restartErr := m.runner.Output(ctx, systemd.SystemctlBinary, "--system", "restart", "--", watchdogUnit)
	if restartErr == nil {
		return nil
	}
	rollbackErr := atomicWriteWatchdogPolicy(m.policyPath, previous)
	if rollbackErr != nil {
		return errors.Join(
			fmt.Errorf("restart Watchdog after policy update: %w", restartErr),
			fmt.Errorf("restore previous Watchdog policy: %w", rollbackErr),
		)
	}
	return fmt.Errorf("restart Watchdog after policy update: %w", restartErr)
}

// renderWatchdogPolicy serializes API targets while retaining internal critical flags.
func renderWatchdogPolicy(targets []contract.WatchdogTarget, criticalByUnit map[string]bool) ([]byte, error) {
	if err := validateWatchdogTargets(targets); err != nil {
		return nil, err
	}
	var builder strings.Builder
	builder.WriteString("[watchdog]\nunits=")
	names := make([]string, len(targets))
	for i, target := range targets {
		names[i] = target.Unit
	}
	builder.WriteString(strings.Join(names, ","))
	builder.WriteString("\n")
	for _, target := range targets {
		fmt.Fprintf(&builder, "\n[unit.%s]\nexpected_state=%s\n", target.Unit, target.DesiredState)
		if target.ExpectedEnablement != "" {
			fmt.Fprintf(&builder, "expected_enablement=%s\n", target.ExpectedEnablement)
		}
		fmt.Fprintf(&builder, "recover=%t\ncritical=%t\n", target.Recover, criticalByUnit[target.Unit])
	}
	return []byte(builder.String()), nil
}

// validateWatchdogTargets enforces the policy-file contract before persistence.
func validateWatchdogTargets(targets []contract.WatchdogTarget) error {
	if len(targets) > 32 {
		return errors.New("too many Watchdog targets")
	}
	seen := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if !systemd.ValidUnitName(target.Unit) {
			return errors.New("invalid Watchdog target unit")
		}
		if target.DesiredState != "running" && target.DesiredState != "stopped" {
			return errors.New("invalid Watchdog desired state")
		}
		if target.ExpectedEnablement != "" && !systemd.ValidEnablementState(target.ExpectedEnablement) {
			return errors.New("invalid Watchdog expected enablement")
		}
		if _, exists := seen[target.Unit]; exists {
			return errors.New("duplicate Watchdog target unit")
		}
		seen[target.Unit] = struct{}{}
	}
	return nil
}

// atomicWriteWatchdogPolicy replaces the policy on the same filesystem for atomic visibility.
func atomicWriteWatchdogPolicy(path string, contents []byte) error {
	directory := filepath.Dir(path)
	temporary, err := os.CreateTemp(directory, ".targets.conf.*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o640); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(contents); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	dir, err := os.Open(directory)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
