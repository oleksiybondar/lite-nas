package main

import (
	"slices"
	"testing"

	contract "lite-nas/shared/contracts/networkmanager"
)

// TestRouteArgs verifies that route mutations select an explicit family,
// table, protocol, and metric while rejecting untrusted argument tokens.
func TestRouteArgs(t *testing.T) {
	route := contract.Route{Destination: "2001:db8::/32", Gateway: "fe80::1", Device: "eth0"}
	args, err := routeArgs("delete", route)
	want := []string{"-6", "route", "delete", "2001:db8::/32", "via", "fe80::1", "dev", "eth0", "table", "main", "proto", "static", "metric", "1024"}
	if err != nil || !slices.Equal(args, want) {
		t.Fatalf("got %v, %v; want %v", args, err, want)
	}
	for _, invalid := range []contract.Route{
		{Destination: "2001:db8::1/32", Device: "eth0"},
		{Destination: "2001:db8::/32", Gateway: "192.0.2.1"},
		{Destination: "192.0.2.0/24", Device: "-batch"},
		{Destination: "192.0.2.0/24"},
	} {
		if _, err := routeArgs("add", invalid); err == nil {
			t.Errorf("accepted invalid route %+v", invalid)
		}
	}
}

// TestFirewallRuleDeletion verifies that deletion uses a validated rule
// specification instead of an index that can change after inventory is read.
func TestFirewallRuleDeletion(t *testing.T) {
	rule := contract.Rule{Action: "deny", Port: 443, Protocol: "tcp", Source: "192.0.2.0/24"}
	args, err := ruleArgs("delete", rule)
	want := []string{"--force", "delete", "deny", "in", "from", "192.0.2.0/24", "to", "any", "port", "443", "proto", "tcp"}
	if err != nil || !slices.Equal(args, want) {
		t.Fatalf("got %v, %v; want %v", args, err, want)
	}
	rule.Source = "192.0.2.1/24"
	if _, err := ruleArgs("delete", rule); err == nil {
		t.Fatal("accepted a noncanonical source")
	}
}
