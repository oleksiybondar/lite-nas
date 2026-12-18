package systemd

import "testing"

// TestValidUnitName verifies literal systemd escapes remain safe command operands.
func TestValidUnitName(t *testing.T) {
	for _, test := range []struct {
		name string
		unit string
		want bool
	}{
		{"ordinary", "ssh.service", true},
		{"escaped instance", `systemd-fsck@dev-disk-by\x2duuid-4DE9\x2d3F40.service`, true},
		{"colon instance", "example@device:1.service", true},
		{"option", "--host=evil.service", false},
		{"path", "../ssh.service", false},
		{"wildcard", "ssh*.service", false},
		{"malformed escape", `example\xZZ.service`, false},
		{"bare backslash", `example\name.service`, false},
		{"missing suffix", "ssh", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := ValidUnitName(test.unit); got != test.want {
				t.Fatalf("ValidUnitName(%q) = %t, want %t", test.unit, got, test.want)
			}
		})
	}
}
