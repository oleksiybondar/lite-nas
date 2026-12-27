package main

import (
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	contract "lite-nas/shared/contracts/networkmanager"
	"lite-nas/shared/parsers/ufw"
)

const (
	ruleAlreadyPresent = "rule_already_present"
	ruleAlreadyAbsent  = "rule_already_absent"
)

// mutateFirewall verifies persistent rule state while the host executor owns
// the socket connection. UFW can print success even when writing rules fails.
func mutateFirewall(operation contract.Operation, arguments []string, run func(...string) (string, error)) (string, error) {
	before, err := firewallRules(run)
	if err != nil {
		return "", err
	}
	output, err := run(arguments...)
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "ERROR:") {
			return "", errors.New("UFW reported an error while applying the rule")
		}
	}
	after, err := firewallRules(run)
	if err != nil {
		return "", err
	}
	return verifyFirewallMutation(operation, before, after)
}

// firewallRules reads configured rules independently of UFW's activation state.
func firewallRules(run func(...string) (string, error)) ([]string, error) {
	report, err := run("show", "added")
	if err != nil {
		return nil, err
	}
	rules, err := ufw.ParseAdded(report)
	if err != nil {
		return nil, fmt.Errorf("read back UFW rules: %w", err)
	}
	return rules, nil
}

// verifyFirewallMutation distinguishes a successful change from a no-op and
// refuses success if the requested state cannot be found in UFW's own report.
func verifyFirewallMutation(operation contract.Operation, before, after []string) (string, error) {
	want := *operation.Rule
	want.Source = comparableSource(want.Source)
	present := slices.ContainsFunc(after, func(command string) bool {
		rule := firewallDeleteOperand(command)
		if rule == nil {
			return false
		}
		rule.Source = comparableSource(rule.Source)
		return *rule == want
	})
	adding := operation.Kind == "add"
	if present != adding {
		return "", errors.New("UFW rule did not reach the requested state")
	}
	if !slices.Equal(before, after) {
		return "", nil
	}
	if adding {
		return ruleAlreadyPresent, nil
	}
	return ruleAlreadyAbsent, nil
}

// comparableSource treats a host CIDR and the same individual address as
// equivalent because UFW may render either spelling.
func comparableSource(source string) string {
	if address, err := netip.ParseAddr(source); err == nil {
		return address.String()
	}
	prefix, err := netip.ParsePrefix(source)
	if err != nil {
		return source
	}
	if prefix.Bits() == prefix.Addr().BitLen() {
		return prefix.Addr().String()
	}
	return prefix.String()
}
