package main

import (
	"slices"
	"strings"
	"testing"

	contract "lite-nas/shared/contracts/networkmanager"
)

// TestFirewallMutationRequiresReadback covers the zero exit status returned
// by UFW when a temporary-file failure prevents the rule from being saved.
func TestFirewallMutationRequiresReadback(t *testing.T) {
	const empty = "Added user rules (see 'ufw status' for running firewall):\n(None)"
	const added = "Added user rules (see 'ufw status' for running firewall):\nufw allow 443/tcp"
	for _, test := range []struct {
		name, kind, before, after, want string
		wantError                       bool
	}{
		{name: "lost add", kind: "add", before: empty, after: empty, wantError: true},
		{name: "saved add", kind: "add", before: empty, after: added},
		{name: "duplicate", kind: "add", before: added, after: added, want: ruleAlreadyPresent},
		{name: "lost delete", kind: "delete", before: added, after: added, wantError: true},
		{name: "saved delete", kind: "delete", before: added, after: empty},
		{name: "missing delete", kind: "delete", before: empty, after: empty, want: ruleAlreadyAbsent},
	} {
		t.Run(test.name, func(t *testing.T) {
			operation := contract.Operation{
				Kind: test.kind,
				Rule: &contract.Rule{Action: "allow", Port: 443, Protocol: "tcp"},
			}
			arguments, err := ruleArgs(operation.Kind, *operation.Rule)
			if err != nil {
				t.Fatal(err)
			}
			var calls []string
			outcome, err := mutateFirewall(operation, arguments, func(args ...string) (string, error) {
				calls = append(calls, strings.Join(args, " "))
				switch len(calls) {
				case 1:
					return test.before, nil
				case 2:
					return "Rules updated", nil
				default:
					return test.after, nil
				}
			})
			if want := []string{"show added", strings.Join(arguments, " "), "show added"}; !slices.Equal(calls, want) {
				t.Errorf("commands = %v; want %v", calls, want)
			}
			if outcome != test.want || (err != nil) != test.wantError {
				t.Errorf("outcome = %q, err = %v; want %q (error: %t)", outcome, err, test.want, test.wantError)
			}
		})
	}
}

// TestFirewallMutationNormalizesHostPrefixes verifies the write when UFW
// reduces an address-sized CIDR to a single address.
func TestFirewallMutationNormalizesHostPrefixes(t *testing.T) {
	operation := contract.Operation{
		Kind: "add",
		Rule: &contract.Rule{Action: "allow", Source: "2001:0db8::1/128", Port: 443, Protocol: "tcp"},
	}
	after := []string{"allow from 2001:db8::1 to any port 443 proto tcp"}
	if _, err := verifyFirewallMutation(operation, nil, after); err != nil {
		t.Fatal(err)
	}
}

// TestFirewallCommandPreservesTemporaryDirectory verifies the required host
// sandbox setting reaches UFW without exporting it to the route command.
func TestFirewallCommandPreservesTemporaryDirectory(t *testing.T) {
	const directory = "/run/lite-nas-firewall-command-test"
	t.Setenv("TMPDIR", directory)
	if !slices.Contains(hostCommandEnvironment(contract.FirewallService), "TMPDIR="+directory) {
		t.Fatal("firewall command lost its private temporary directory")
	}
	if slices.Contains(hostCommandEnvironment(contract.NetworkService), "TMPDIR="+directory) {
		t.Fatal("route command received the firewall-specific environment")
	}
}
