package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"lite-nas/services/log-analysis/plugins"
	sharedlogger "lite-nas/shared/logger"
)

// Requirements: security-monitoring/IR-004.
func TestSharedDeadlineTickReachesEachReadyPluginDespiteBusySubscriber(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	ticks := make(chan struct{}, 2)
	for range cap(ticks) {
		ticks <- struct{}{}
	}
	close(ticks)
	busy, first, second := make(chan struct{}, 1), make(chan struct{}, 1), make(chan struct{}, 1)
	busy <- struct{}{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		broadcastDeadlineTicks(ctx, ticks, []chan<- struct{}{busy, first, second})
	}()
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("broadcast blocked on a busy plugin")
	}

	if got := [3]int{len(busy), len(first), len(second)}; got != [3]int{1, 1, 1} {
		t.Fatalf("pending deadline checks = %v, want one per plugin", got)
	}
}

// Requirements: security-monitoring/FR-001.
func TestSampleRulesLoad(t *testing.T) {
	t.Parallel()
	path := "../../configs/etc/lite-nas/log-analysis/rules.d"
	if _, err := loadRulesFile(path); err != nil {
		t.Fatalf("sample rules: %v", err)
	}
}

// Requirements: security-monitoring/FR-010.
func TestFileServiceAccessRuleMatchesDenial(t *testing.T) {
	t.Parallel()
	rule := mustSampleRule(t, "container_file_service_access_denied")
	if !rule.matches("<12>1 now nas lite-nas-file-service 1 - - access_denied user=alice") {
		t.Fatal("File Service access denial did not match")
	}
}

// Requirements: security-monitoring/FR-010.
func TestStreamServiceAccessRuleMatchesDenial(t *testing.T) {
	t.Parallel()
	rule := mustSampleRule(t, "container_stream_service_access_denied")
	if !rule.matches("<12>1 now nas lite-nas-stream-service 1 - - access_denied user=alice") {
		t.Fatal("Stream Service access denial did not match")
	}
}

// Requirements: security-monitoring/FR-011.
func TestNetworkSecurityFileSourceSelectsTaggedImfile(t *testing.T) {
	t.Parallel()
	spec, err := loadRulesFile("../../configs/etc/lite-nas/log-analysis/rules.d")
	if err != nil {
		t.Fatalf("load packaged rules: %v", err)
	}
	for _, source := range spec.Sources {
		if source.ID != "container_network_security" {
			continue
		}
		record := rsyslogRecord{Facility: "local0", Input: "imfile", Program: "lite-nas-network-security"}
		if !source.selects(record) {
			t.Fatal("Network Security imfile record was not selected")
		}
		return
	}
	t.Fatal("Network Security source was not configured")
}

// Requirements: security-monitoring/FR-011.
func TestNetworkSecurityHasNoOrdinaryErrorIncidentRule(t *testing.T) {
	t.Parallel()
	spec, err := loadRulesFile("../../configs/etc/lite-nas/log-analysis/rules.d")
	if err != nil {
		t.Fatalf("load packaged rules: %v", err)
	}
	for _, rule := range spec.Rules {
		if rule.Source == "container_network_security" {
			t.Fatalf("Network Security ordinary log source has incident rule %q", rule.ID)
		}
	}
}

// Requirements: security-monitoring/FR-011.
// TestDockerAuditRulesSelectTheirContainer checks the shipped imfile selectors
// and fixed event patterns for every deployed Docker service.
func TestDockerAuditRulesSelectTheirContainer(t *testing.T) {
	t.Parallel()
	cases := []struct {
		container string
		event     string
	}{
		{"lite-nas-auth", "account_session_revocation_rejected"},
		{"lite-nas-docker-manager", "authorization_denied"},
		{"lite-nas-moments", "http_access_denied status=403"},
		{"lite-nas-moments-media-processor", "invalid_media_request"},
		{"lite-nas-moments-captions", "caption_grant_rejected"},
		{"lite-nas-moments-vectors", "invalid_vector_request"},
		{"lite-nas-moments-translate", "invalid_translation_request"},
		{"lite-nas-zfs-manager", "authorization_denied"},
		{"lite-nas-users-manager", "authorization_denied"},
		{"lite-nas-journal-manager", "authorization_denied"},
	}
	spec, err := loadRulesFile("../../configs/etc/lite-nas/log-analysis/rules.d")
	if err != nil {
		t.Fatalf("load packaged rules: %v", err)
	}
	for _, testCase := range cases {
		t.Run(testCase.container, func(t *testing.T) {
			t.Parallel()
			sourceID := "container_" + strings.ReplaceAll(strings.TrimPrefix(testCase.container, "lite-nas-"), "-", "_")
			for _, source := range spec.Sources {
				if source.ID != sourceID {
					continue
				}
				record := rsyslogRecord{Facility: "local0", Input: "imfile", Program: testCase.container}
				if !source.selects(record) {
					t.Fatal("container imfile record was not selected")
				}
				return
			}
			t.Fatal("container source was not configured")
		})
		t.Run(testCase.container+" rule", func(t *testing.T) {
			t.Parallel()
			id := "container_" + strings.ReplaceAll(strings.TrimPrefix(testCase.container, "lite-nas-"), "-", "_") + "_security_rejection"
			rule := mustSampleRule(t, id)
			if !rule.matches("<12>1 now nas app 1 - - security_audit event=" + testCase.event) {
				t.Fatal("explicit container security event did not match")
			}
		})
		t.Run(testCase.container+" ignores embedded marker", func(t *testing.T) {
			t.Parallel()
			id := "container_" + strings.ReplaceAll(strings.TrimPrefix(testCase.container, "lite-nas-"), "-", "_") + "_security_rejection"
			rule := mustSampleRule(t, id)
			if rule.matches("<12>1 now nas app 1 - - ordinary error=security_audit event=" + testCase.event) {
				t.Fatal("embedded audit marker matched")
			}
		})
		t.Run(testCase.container+" rejects another tag", func(t *testing.T) {
			t.Parallel()
			sourceID := "container_" + strings.ReplaceAll(strings.TrimPrefix(testCase.container, "lite-nas-"), "-", "_")
			for _, source := range spec.Sources {
				if source.ID != sourceID {
					continue
				}
				record := rsyslogRecord{Facility: "local0", Input: "imfile", Program: "another-container"}
				if source.selects(record) {
					t.Fatal("another container tag was accepted")
				}
				return
			}
			t.Fatal("container source was not configured")
		})
	}
}

// Requirements: security-monitoring/FR-011.
// TestMomentsForbiddenAuditIsNotRouted checks the broad 403 audit remains available
// in service logs without creating an alert for routine authorization denials.
func TestMomentsForbiddenAuditIsNotRouted(t *testing.T) {
	t.Parallel()
	spec, err := loadRulesFile("../../configs/etc/lite-nas/log-analysis/rules.d")
	if err != nil {
		t.Fatalf("load packaged rules: %v", err)
	}
	var momentsRule *ruleSpec
	for index := range spec.Rules {
		if spec.Rules[index].ID == "container_moments_security_rejection" {
			momentsRule = &spec.Rules[index]
			break
		}
	}
	if momentsRule == nil {
		t.Fatal("Moments HTTP 403 rule was not configured")
	}
	routes, err := buildRoutes(rulesFile{Rules: []ruleSpec{*momentsRule}}, nil)
	if err != nil {
		t.Fatalf("build disabled Moments rule routes: %v", err)
	}
	if len(routes[momentsRule.Source]) != 0 {
		t.Fatal("routine Moments HTTP 403 events were routed to alerting")
	}
}

// Requirements: security-monitoring/FR-011.
// TestNginxForbiddenAccessIsNotRouted checks routine Nginx HTTP 403 responses
// remain in access logs without creating an alert.
func TestNginxForbiddenAccessIsNotRouted(t *testing.T) {
	t.Parallel()
	spec, err := loadRulesFile("../../configs/etc/lite-nas/log-analysis/rules.d")
	if err != nil {
		t.Fatalf("load packaged rules: %v", err)
	}
	var nginxRule *ruleSpec
	for index := range spec.Rules {
		if spec.Rules[index].ID == "container_nginx_access_denied" {
			nginxRule = &spec.Rules[index]
			break
		}
	}
	if nginxRule == nil {
		t.Fatal("Nginx HTTP 403 rule was not configured")
	}
	routes, err := buildRoutes(rulesFile{Rules: []ruleSpec{*nginxRule}}, nil)
	if err != nil {
		t.Fatalf("build disabled Nginx rule routes: %v", err)
	}
	if len(routes[nginxRule.Source]) != 0 {
		t.Fatal("routine Nginx HTTP 403 events were routed to alerting")
	}
}

// Requirements: security-monitoring/FR-001.
func TestDetectionMessageIdentifiesAuthenticationChannel(t *testing.T) {
	t.Parallel()
	cases := []struct {
		service string
		channel string
	}{
		{service: "litenas-auth", channel: "Web/API"},
		{service: "sshd", channel: "SSH/CLI"},
		{service: "su-l", channel: "local CLI"},
	}
	for _, testCase := range cases {
		t.Run(testCase.service, func(t *testing.T) {
			t.Parallel()
			message := detectionMessage("Security detection recorded", plugins.Detection{
				RuleID: "pam_password_guessing", Service: testCase.service,
			})
			if !strings.Contains(message, "via "+testCase.channel) {
				t.Fatalf("message %q does not identify channel %q", message, testCase.channel)
			}
		})
	}
}

// Requirements: security-monitoring/FR-006.
func TestDetectionMessageIdentifiesUSBDevice(t *testing.T) {
	t.Parallel()
	message := detectionMessage("Security rule triggered", plugins.Detection{
		RuleID: "usb_device_connected", Device: "3-5 203a:fff9",
	})
	if message != "Security rule triggered: usb_device_connected device 3-5 203a:fff9" {
		t.Fatalf("message = %q", message)
	}
}

// Requirements: security-monitoring/FR-006.
func TestSampleUSBRuleIgnoresRootHub(t *testing.T) {
	t.Parallel()
	rule := mustSampleRule(t, "usb_device_connected")
	if rule.matches("usb 1-0: New USB device found, idVendor=1d6b, idProduct=0002, bcdDevice= 6.08") {
		t.Fatal("root hub enumeration matched the USB device rule")
	}
}

// Requirements: security-monitoring/FR-006.
func TestSampleUSBRuleMatchesConnectedDevice(t *testing.T) {
	t.Parallel()
	rule := mustSampleRule(t, "usb_device_connected")
	if !rule.matches("usb 3-5: New USB device found, idVendor=203a, idProduct=fff9, bcdDevice= 1.00") {
		t.Fatal("connected USB device did not match the USB device rule")
	}
}

// mustSampleRule compiles one enabled rule from the packaged rules file.
func mustSampleRule(t *testing.T, id string) compiledRule {
	t.Helper()
	spec, err := loadRulesFile("../../configs/etc/lite-nas/log-analysis/rules.d")
	if err != nil {
		t.Fatalf("sample rules: %v", err)
	}
	for _, rule := range spec.Rules {
		if rule.ID == id {
			compiled, err := compileRulePatterns(rule)
			if err != nil {
				t.Fatalf("compile %s: %v", id, err)
			}
			return compiled
		}
	}
	t.Fatalf("sample rule %s not found", id)
	return compiledRule{}
}

// Requirements: security-monitoring/FR-001.
func TestFanoutReachesTwoPluginInstancesOnOneSource(t *testing.T) {
	t.Parallel()
	output := make(chan plugins.Detection, 2)
	instances, err := constructInstances([]instanceSpec{
		{ID: "account", Enabled: true, Type: "keyed_threshold", Threshold: 3, Window: "2m", Cooldown: "10m", Idle: "30m", KeyBy: "account", MaxKeys: 16},
		{ID: "source", Enabled: true, Type: "keyed_threshold", Threshold: 12, Window: "5m", Cooldown: "30m", Idle: "1h", KeyBy: "source", MaxKeys: 16},
	}, "SEC", output, sharedlogger.NewNop())
	if err != nil {
		t.Fatalf("construct instances: %v", err)
	}
	spec := rulesFile{Rules: []ruleSpec{
		{ID: "account_rule", Enabled: true, Source: "auth", Category: "account", Pattern: "authentication failure", Instance: "account", Severity: "warning"},
		{ID: "source_rule", Enabled: true, Source: "auth", Category: "probing", Pattern: "authentication failure", Instance: "source", Severity: "critical"},
	}}
	routes, err := buildRoutes(spec, instances)
	if err != nil {
		t.Fatalf("build routes: %v", err)
	}
	input := make(chan logRecord, 1)
	input <- logRecord{SourceID: "auth", Message: "authentication failure", Account: "alice", SourceAddress: "192.0.2.4"}
	close(input)
	dispatcher := newDispatchWorker(input, nil, routes, instances, sharedlogger.NewNop())
	dispatcher.run(nil)
	if len(instances["account"].Input()) != 1 || len(instances["source"].Input()) != 1 {
		t.Fatal("fanout missed a plugin instance")
	}
}

// Requirements: security-monitoring/FR-009, security-monitoring/IR-004.
func TestLockoutRuleCapturesAccountBeforeKeyedPlugin(t *testing.T) {
	t.Parallel()
	output := make(chan plugins.Detection, 1)
	instances, err := constructInstances([]instanceSpec{{
		ID: "lockout", Enabled: true, Type: "keyed_threshold", Threshold: 1,
		Window: "75m", Cooldown: "75m", Idle: "2h", KeyBy: "account", MaxKeys: 16,
	}}, "SEC", output, sharedlogger.NewNop())
	if err != nil {
		t.Fatalf("construct lockout instance: %v", err)
	}
	rule := mustSampleRule(t, "pam_account_lockout").spec
	rule.Instance = "lockout"
	routes, err := buildRoutes(rulesFile{Rules: []ruleSpec{rule}}, instances)
	if err != nil {
		t.Fatalf("build lockout route: %v", err)
	}
	input := make(chan logRecord, 1)
	input <- logRecord{SourceID: "auth", Message: "pam_faillock(sshd:auth): Consecutive login failures for user alice account temporarily locked"}
	close(input)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	instances["lockout"].Start(ctx, nil)
	newDispatchWorker(input, nil, routes, instances, sharedlogger.NewNop()).run(nil)
	<-instances["lockout"].Done()
	effect := <-output
	if effect.Account != "alice" {
		t.Fatalf("lockout account = %q, want alice", effect.Account)
	}
}

// Requirements: security-monitoring/IR-004.
func TestConstructInstancesRejectsInvalidPluginDefinitions(t *testing.T) {
	t.Parallel()
	valid := instanceSpec{
		ID: "known", Enabled: true, Type: "threshold", Threshold: 2,
		Window: "1m", Cooldown: "1m", Idle: "2m", KeyBy: "global", MaxKeys: 16,
	}
	cases := []struct {
		name  string
		specs []instanceSpec
	}{
		{name: "unknown type", specs: []instanceSpec{{ID: "unknown", Enabled: true, Type: "absent"}}},
		{name: "bad threshold", specs: []instanceSpec{{ID: "bad", Enabled: true, Type: "threshold", Threshold: 0, Window: "1m", Cooldown: "1m", Idle: "2m", KeyBy: "global", MaxKeys: 16}}},
		{name: "duplicate ID", specs: []instanceSpec{valid, valid}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			if _, err := constructInstances(testCase.specs, "SEC", make(chan plugins.Detection, 1), sharedlogger.NewNop()); err == nil {
				t.Fatal("invalid plugin instances accepted")
			}
		})
	}
}
