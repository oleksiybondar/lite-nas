package ufw

import (
	"reflect"
	"testing"
)

// TestParseStatus verifies the active and inactive states emitted by UFW.
func TestParseStatus(t *testing.T) {
	for _, test := range []struct {
		report string
		want   Status
	}{
		{"Status: active\nLogging: on (low)", StatusActive},
		{"Status: inactive\r\n", StatusInactive},
	} {
		got, err := ParseStatus(test.report)
		if err != nil || got != test.want {
			t.Errorf("ParseStatus(%q) = %q, %v; want %q", test.report, got, err, test.want)
		}
	}
}

// TestParseAdded preserves report order and quoting for both callers.
func TestParseAdded(t *testing.T) {
	got, err := ParseAdded("Added user rules (see 'ufw status' for running firewall):\nufw allow 'Web Server' comment 'public site'\nufw route allow 443/tcp\n")
	want := []string{"allow 'Web Server' comment 'public site'", "route allow 443/tcp"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseAdded = %q, %v; want %q", got, err, want)
	}
}

// TestParseAddedEmpty verifies the explicit marker used when no rules are configured.
func TestParseAddedEmpty(t *testing.T) {
	got, err := ParseAdded("Added user rules (see 'ufw status' for running firewall):\n(None)\n")
	if err != nil || len(got) != 0 {
		t.Fatalf("ParseAdded = %q, %v; want no rules", got, err)
	}
}

// TestParseRule decodes a routed rule and preserves quoted operands.
func TestParseRule(t *testing.T) {
	got, err := ParseRule("route allow 'Web Server' comment 'public site'")
	want := Rule{Kind: "route", Action: "allow", Arguments: []string{"Web Server", "comment", "public site"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseRule = %+v, %v; want %+v", got, err, want)
	}
}

// TestUFWParserRejectsMalformedReports verifies that corrupted output fails closed.
func TestUFWParserRejectsMalformedReports(t *testing.T) {
	if _, err := ParseStatus("Logging: on"); err == nil {
		t.Error("accepted a report missing the status header")
	}
	if _, err := ParseAdded("Added user rules:\n(None)\nufw allow 443/tcp"); err == nil {
		t.Error("accepted a report mixing the empty marker with a firewall rule")
	}
	if _, err := ParseRule("allow 443/tcp comment 'can't parse'"); err == nil {
		t.Error("accepted ambiguous quoting")
	}
}

// TestInboundPort recognizes only supported single-port inbound rule syntax.
func TestInboundPort(t *testing.T) {
	for _, test := range []struct {
		command string
		want    InboundPortRule
	}{
		{"allow 443/tcp", InboundPortRule{Action: "allow", Port: 443, Protocol: "tcp"}},
		{"deny in from 192.0.2.0/24 to any port 53 proto udp", InboundPortRule{Action: "deny", Source: "192.0.2.0/24", Port: 53, Protocol: "udp"}},
		{"route allow 443/tcp", InboundPortRule{}},
		{"allow in on eth0 to any port 443 proto tcp", InboundPortRule{}},
		{"allow 443/tcp comment 'public site'", InboundPortRule{}},
		{"allow 65536/tcp", InboundPortRule{}},
	} {
		rule, err := ParseRule(test.command)
		if err != nil {
			t.Fatalf("ParseRule(%q): %v", test.command, err)
		}
		got, ok := rule.InboundPort()
		if got != test.want || ok != (test.want.Port != 0) {
			t.Errorf("InboundPort for %q = %+v, %t; want %+v", test.command, got, ok, test.want)
		}
	}
}
