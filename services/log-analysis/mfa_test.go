package main

import (
	"fmt"
	"testing"
)

// TestPackagedMFALoginRule checks that only login-related OTP failures match.
func TestPackagedMFALoginRule(t *testing.T) {
	spec, err := loadRulesFile("../../configs/etc/lite-nas/log-analysis/rules.d")
	if err != nil {
		t.Fatal(err)
	}
	var rule compiledRule
	for _, item := range spec.Rules {
		if item.ID == "mfa_login_failed" {
			rule, err = compileRulePatterns(item)
			if err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if rule.match == nil {
		t.Fatal("packaged login OTP rule missing")
	}
	for _, test := range []struct {
		service string
		want    bool
	}{
		{service: "sshd", want: true},
		{service: "login", want: true},
		{service: "su-l", want: true},
		{service: "litenas-auth", want: true},
		{service: "litenas-mfa-settings", want: false},
		{service: "sudo", want: false},
	} {
		t.Run(test.service, func(t *testing.T) {
			datagram := fmt.Sprintf(`{"timestamp":"2026-01-01T00:00:00Z","facility":"authpriv","input":"imuxsock","program":"%s(pam_google_auth)","message":" Invalid verification code for alice"}`, test.service)
			record := mustNormalize(t, sourceSpec{ID: "auth", Format: formatAuth}, datagram)
			if got := rule.match.MatchString(record.Message); got != test.want {
				t.Fatalf("rule matched %q = %t", record.Message, got)
			}
		})
	}
}
