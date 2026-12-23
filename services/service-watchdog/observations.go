package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"lite-nas/shared/systemd"
)

// watchdogSnapshot contains runtime and enablement observations for one reconciliation.
type watchdogSnapshot struct {
	states     map[string]systemd.UnitState
	enablement map[string]string
}

// watchdogStatusOutput runs a bounded, read-only systemctl request.
func watchdogStatusOutput(ctx context.Context, args ...string) ([]byte, error) {
	commandCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	command := exec.CommandContext(commandCtx, systemd.SystemctlBinary, args...)
	command.Env = []string{"PATH=/usr/bin:/bin", "LANG=C", "SYSTEMD_COLORS=0"}
	return command.Output()
}

// readWatchdogSnapshot batches runtime inspection and fresh unit-file state.
// Unit-file state is fetched independently of systemd's loaded unit properties.
func readWatchdogSnapshot(ctx context.Context, names, enablementNames []string, output func(context.Context, ...string) ([]byte, error)) (watchdogSnapshot, error) {
	var snapshot watchdogSnapshot
	if len(names) == 0 {
		return snapshot, nil
	}
	for _, name := range names {
		if !systemd.ValidUnitName(name) {
			return snapshot, fmt.Errorf("invalid watchdog unit name %q", name)
		}
	}
	for _, name := range enablementNames {
		if !systemd.ValidUnitName(name) {
			return snapshot, fmt.Errorf("invalid watchdog enablement unit name %q", name)
		}
	}
	args := []string{"--system", "show", "--all", "--no-pager", "--property=Id,Names,LoadState,ActiveState,SubState", "--"}
	status, err := output(ctx, append(args, names...)...)
	if err != nil {
		return snapshot, fmt.Errorf("systemctl show: %w", err)
	}
	snapshot.states, err = parseWatchdogUnitStates(string(status), names)
	if err != nil || len(enablementNames) == 0 {
		return snapshot, err
	}
	args = []string{"--system", "list-unit-files", "--type=service", "--no-legend", "--no-pager", "--full", "--"}
	files, err := output(ctx, append(args, enablementNames...)...)
	if err != nil {
		return snapshot, fmt.Errorf("systemctl list-unit-files: %w", err)
	}
	snapshot.enablement = parseWatchdogEnablement(string(files), enablementNames)
	return snapshot, nil
}

// parseWatchdogUnitStates indexes configured names and aliases by identity,
// independently of output order. Missing units have no actionable state.
func parseWatchdogUnitStates(output string, names []string) (map[string]systemd.UnitState, error) {
	requested := make(map[string]bool, len(names))
	for _, name := range names {
		requested[name] = true
	}

	states := make(map[string]systemd.UnitState, len(names))
	for block := range strings.SplitSeq(strings.TrimSpace(output), "\n\n") {
		if block == "" {
			continue
		}
		properties := make(map[string]string, 5)
		for line := range strings.SplitSeq(block, "\n") {
			key, value, ok := strings.Cut(line, "=")
			if _, duplicate := properties[key]; !ok || duplicate {
				return nil, fmt.Errorf("malformed systemctl show property")
			}
			properties[key] = value
		}
		id := properties["Id"]
		load := properties["LoadState"]
		if load == "not-found" {
			continue
		}
		active, sub := properties["ActiveState"], properties["SubState"]
		if !systemd.ValidUnitName(id) || load == "" || active == "" || sub == "" || len(active) > 128 || len(sub) > 128 ||
			strings.ContainsAny(active+sub, "\x00\r") {
			return nil, fmt.Errorf("invalid systemctl show record for %q", id)
		}

		// Id is canonical. Names includes the aliases the policy may use.
		for _, name := range append(strings.Fields(properties["Names"]), id) {
			if !requested[name] {
				continue
			}
			state := systemd.UnitState{Unit: name, ActiveState: active, SubState: sub}
			if previous, found := states[name]; found && previous != state {
				return nil, fmt.Errorf("conflicting systemctl show records for %q", name)
			}
			states[name] = state
		}
	}
	return states, nil
}

// parseWatchdogEnablement keeps factual states for the requested unit filenames.
func parseWatchdogEnablement(output string, names []string) map[string]string {
	requested := make(map[string]bool, len(names))
	for _, name := range names {
		requested[name] = true
	}
	states := make(map[string]string, len(names))
	for line := range strings.SplitSeq(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && requested[fields[0]] && systemd.ValidEnablementState(fields[1]) {
			states[fields[0]] = fields[1]
		}
	}
	return states
}
