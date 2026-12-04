package main

import (
	"testing"

	contract "lite-nas/shared/contracts/networkmanager"
)

// TestRouteInventory verifies that only simple, static routes expose exact delete operands.
func TestRouteInventory(t *testing.T) {
	result, err := inventory(contract.NetworkService, []string{
		`[{"dst":"default","gateway":"192.0.2.1","dev":"eth0","protocol":"dhcp","metric":100},{"dst":"198.51.100.8","dev":"eth0","protocol":"static","metric":5},{"dst":"203.0.113.0/24","dev":"eth0","protocol":"static","nhid":1}]`,
		`[{"dst":"default","dev":"eth1","gateway":"fe80::1","protocol":"static"}]`,
	})
	if err != nil || len(result.Entries) != 4 {
		t.Fatalf("route inventory: %+v, %v", result, err)
	}
	for i, want := range []struct {
		destination string
		deletable   bool
	}{
		{"0.0.0.0/0", false},
		{"198.51.100.8/32", true},
		{"203.0.113.0/24", false},
		{"::/0", true},
	} {
		entry := result.Entries[i]
		if entry.Label != want.destination || (entry.Route != nil) != want.deletable {
			t.Errorf("entry %d: %+v, want %+v", i, entry, want)
		}
	}
}

// TestFirewallInventory verifies that inactive UFW still lists rules and that
// exact-specification deletion excludes routed, interface-specific and broad rules.
func TestFirewallInventory(t *testing.T) {
	result, err := inventory(contract.FirewallService, []string{
		"Status: inactive",
		"Added user rules (see 'ufw status' for running firewall):\nufw allow 443/tcp\nufw deny from 192.0.2.0/24 to any port 53 proto udp\nufw route allow 443/tcp\nufw deny in on eth0 to any port 22 proto tcp\nufw allow 443",
	})
	if err != nil || result.FirewallStatus != "inactive" || len(result.Entries) != 5 {
		t.Fatalf("firewall inventory: %+v, %v", result, err)
	}
	for i, entry := range result.Entries {
		if (entry.Rule != nil) != (i < 2) {
			t.Errorf("unexpected delete operand for %q: %+v", entry.Label, entry.Rule)
		}
	}
}
