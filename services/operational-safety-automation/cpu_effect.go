package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"lite-nas/shared/automationhost"
)

const (
	cpuPolicyRoot = "/sys/devices/system/cpu/cpufreq"
)

const cpuCapSocket = "/run/lite-nas-operational-safety-automation-effect/host.sock"

type cpuCapRequest struct {
	Cap      string
	Expected string
	Manual   bool
}

var cpuPolicyName = regexp.MustCompile(`^policy[0-9]+$`)

// cpuPolicy records one kernel CPU frequency policy before a change.
type cpuPolicy struct {
	path string
	old  uint64
}

// applyCPUCap validates the requested policy and applies it with cpupower.
func applyCPUCap(ctx context.Context, capKHz, expectedKHz uint64) error {
	if capKHz == 0 {
		return errors.New("CPU cap must be positive")
	}
	return automationhost.Call(ctx, cpuCapSocket, 30*time.Second, cpuCapRequest{Cap: strconv.FormatUint(capKHz, 10), Expected: strconv.FormatUint(expectedKHz, 10)})
}

// applyManualCPUCap applies an authorized cap through cpupower.
func applyManualCPUCap(ctx context.Context, capKHz uint64) error {
	if capKHz == 0 {
		return errors.New("CPU cap must be positive")
	}
	return automationhost.Call(ctx, cpuCapSocket, 30*time.Second, cpuCapRequest{Cap: strconv.FormatUint(capKHz, 10), Expected: "0", Manual: true})
}

// runCPUCapHelperAt applies the fixed policy operation at an injected root for tests.
func runCPUCapHelperAt(root, raw, expectedRaw string) error {
	return runCPUCapHelperAtMode(root, raw, expectedRaw, false)
}

// runCPUCapHelperAtMode shares policy validation while restricting cap relaxation by mode.
func runCPUCapHelperAtMode(root, raw, expectedRaw string, manual bool) error {
	return runCPUCapAtMode(context.Background(), root, raw, expectedRaw, manual)
}

// runCPUCapAtMode validates policy bounds before changing the host limit.
func runCPUCapAtMode(ctx context.Context, root, raw, expectedRaw string, manual bool) error {
	capKHz, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || capKHz == 0 || strconv.FormatUint(capKHz, 10) != raw {
		return errors.New("invalid CPU cap")
	}
	expectedKHz, err := strconv.ParseUint(expectedRaw, 10, 64)
	if err != nil || strconv.FormatUint(expectedKHz, 10) != expectedRaw {
		return errors.New("invalid expected CPU cap")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return err
	}
	policies := make([]cpuPolicy, 0)
	for _, entry := range entries {
		if !cpuPolicyName.MatchString(entry.Name()) || !entry.IsDir() {
			continue
		}
		path := filepath.Join(root, entry.Name())
		old, err := readPolicyNumber(path, "scaling_max_freq")
		if err != nil {
			return err
		}
		min, err := readPolicyNumber(path, "scaling_min_freq")
		if err != nil {
			return err
		}
		hwMax, err := readPolicyNumber(path, "cpuinfo_max_freq")
		if err != nil {
			return err
		}
		hwMin, err := readPolicyNumber(path, "cpuinfo_min_freq")
		if err != nil {
			return err
		}
		if !manual && capKHz > old && (expectedKHz == 0 || old != expectedKHz) {
			return fmt.Errorf("refusing to relax unowned policy %s", entry.Name())
		}
		if capKHz < min || capKHz < hwMin || capKHz > hwMax {
			return fmt.Errorf("cap %d unsupported by %s", capKHz, entry.Name())
		}
		policies = append(policies, cpuPolicy{path: path, old: old})
	}
	if len(policies) == 0 {
		return errors.New("no CPU frequency policy available")
	}
	if root == cpuPolicyRoot {
		// cpupower is the host's standard frequency-policy tool. Keep the
		// preflight checks above so one invalid policy cannot cause a partial change.
		previous := policies[0].old
		for _, policy := range policies[1:] {
			if policy.old != previous {
				return errors.New("CPU policies have different current caps; refusing host-wide cpupower change")
			}
		}
		output, err := setCPUCapWithCPUPower(ctx, capKHz)
		if err != nil {
			return restoreCPUCap(previous, fmt.Errorf("cpupower frequency-set: %w: %s", err, strings.TrimSpace(string(output))))
		}
		for _, policy := range policies {
			got, err := readPolicyNumber(policy.path, "scaling_max_freq")
			if err != nil || got != capKHz {
				return restoreCPUCap(previous, fmt.Errorf("cpupower verification failed for %s: got %d kHz: %w", policy.path, got, err))
			}
		}
		return nil
	}
	changed := make([]cpuPolicy, 0, len(policies))
	for _, policy := range policies {
		if policy.old == capKHz {
			continue
		}
		if err := writePolicyNumber(policy.path, capKHz); err != nil {
			return rollbackCPUPolicies(changed, err)
		}
		changed = append(changed, policy)
		got, err := readPolicyNumber(policy.path, "scaling_max_freq")
		if err != nil || got != capKHz {
			return rollbackCPUPolicies(changed, fmt.Errorf("CPU policy verification failed for %s: %w", policy.path, err))
		}
	}
	return nil
}

// setCPUCapWithCPUPower passes a validated numeric operand to the host utility without a shell.
func setCPUCapWithCPUPower(ctx context.Context, capKHz uint64) ([]byte, error) {
	commandCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return exec.CommandContext(commandCtx, "/usr/bin/cpupower", "frequency-set", "--max", strconv.FormatUint(capKHz, 10)+"kHz").CombinedOutput()
}

// restoreCPUCap uses the same standard utility to recover a uniform prior policy.
func restoreCPUCap(previous uint64, cause error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := setCPUCapWithCPUPower(ctx, previous)
	if err != nil {
		return errors.Join(cause, fmt.Errorf("cpupower rollback: %w: %s", err, strings.TrimSpace(string(output))))
	}
	return cause
}

// readPolicyNumber parses one trusted kernel policy attribute in kHz.
func readPolicyNumber(policyPath, name string) (uint64, error) {
	data, err := os.ReadFile(filepath.Join(policyPath, name))
	if err != nil {
		return 0, err
	}
	value, err := strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
	if err != nil || value == 0 {
		return 0, fmt.Errorf("invalid %s for %s", name, policyPath)
	}
	return value, nil
}

// writePolicyNumber changes one policy's maximum and verifies it at the caller.
func writePolicyNumber(policyPath string, capKHz uint64) error {
	file, err := os.OpenFile(filepath.Join(policyPath, "scaling_max_freq"), os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, writeErr := file.WriteString(strconv.FormatUint(capKHz, 10))
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

// rollbackCPUPolicies attempts to restore every policy modified in this helper call.
func rollbackCPUPolicies(changed []cpuPolicy, cause error) error {
	for index := len(changed) - 1; index >= 0; index-- {
		policy := changed[index]
		if err := writePolicyNumber(policy.path, policy.old); err != nil {
			cause = errors.Join(cause, fmt.Errorf("rollback %s: %w", policy.path, err))
		}
	}
	return cause
}
