package controllers

import "testing"

// TestTunnelIngressNeverSuppliesSessionClientIP ensures Cloudflare's loopback
// origin cannot turn an unverified browser header into mitigation evidence.
func TestTunnelIngressNeverSuppliesSessionClientIP(t *testing.T) {
	if got := verifiedDirectClientIP("tunnel", "198.51.100.10", "192.0.2.10"); got != "" {
		t.Fatalf("tunnel client IP = %q", got)
	}
}

// TestLoopbackListenerCannotSupplyDirectClientIP excludes local HTTPS and
// virtual recovery interfaces from the physical-ingress evidence path.
func TestLoopbackListenerCannotSupplyDirectClientIP(t *testing.T) {
	if got := verifiedDirectClientIP("direct-https", "198.51.100.10", "127.0.0.1"); got != "" {
		t.Fatalf("loopback listener client IP = %q", got)
	}
}

// TestPhysicalRelaySuppliesClientIP verifies the trusted Nginx listener's ingress evidence.
func TestPhysicalRelaySuppliesClientIP(t *testing.T) {
	if got := verifiedDirectClientIP("physical-https", "192.0.2.100", "172.30.82.2"); got != "192.0.2.100" {
		t.Fatalf("physical HTTPS client IP = %q", got)
	}
}

// TestPhysicalRelayExcludesTailnetClientIP verifies tailnet traffic stays outside LAN mitigation.
func TestPhysicalRelayExcludesTailnetClientIP(t *testing.T) {
	if got := verifiedDirectClientIP("physical-https", "100.64.0.10", "172.30.82.2"); got != "" {
		t.Fatalf("tailnet client IP = %q", got)
	}
}

// TestPhysicalRelayRejectsOtherListeners verifies the relay marker is scoped to Nginx's host bridge address.
func TestPhysicalRelayRejectsOtherListeners(t *testing.T) {
	if got := verifiedDirectClientIP("physical-https", "192.0.2.100", "172.30.83.2"); got != "" {
		t.Fatalf("unexpected client IP from another listener = %q", got)
	}
}
