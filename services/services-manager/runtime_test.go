package main

import (
	"context"
	"os"
	"reflect"
	"testing"

	"github.com/go-playground/validator/v10"

	contract "lite-nas/shared/contracts/servicesmanager"
	sharedlogger "lite-nas/shared/logger"
	"lite-nas/shared/testutil/authtokentest"
	"lite-nas/shared/testutil/hostcommandtest"
	"lite-nas/shared/testutil/messagingtest"
)

// warningCaptureLogger records warning messages emitted by RPC rejection paths.
type warningCaptureLogger struct {
	sharedlogger.Logger
	warnings []string
}

// serviceInventoryRunner returns an installed service and records systemctl operations.
type serviceInventoryRunner struct {
	calls      []recordedCommand
	restartErr error
}

// recordedCommand captures one service-manager command invocation.
type recordedCommand struct {
	name string
	args []string
}

// Output returns service rows and records each command.
func (r *serviceInventoryRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	r.calls = append(r.calls, recordedCommand{name: name, args: append([]string(nil), args...)})
	if len(args) > 1 && args[1] == "list-units" {
		return []byte("ssh.service loaded active running OpenSSH server\n"), nil
	}
	if len(args) > 1 && args[1] == "list-unit-files" {
		return []byte("ssh.service enabled enabled\n"), nil
	}
	if len(args) > 1 && args[1] == "restart" {
		return nil, r.restartErr
	}
	return nil, nil
}

// Requirements: services-manager/FR-003.
func TestPackagedWatchdogPolicyLoads(t *testing.T) {
	policy, err := loadWatchdogPolicy("../../configs/etc/lite-nas/service-watchdog-policy.conf")
	if err != nil || len(policy) != 23 {
		t.Fatalf("packaged Watchdog policy has %d targets, error=%v", len(policy), err)
	}
}

// TestWatchdogEscapedUnitPolicyRoundTrip preserves escaped names across persistence.
// Requirements: services-manager/FR-003.
func TestWatchdogEscapedUnitPolicyRoundTrip(t *testing.T) {
	want := []contract.WatchdogTarget{{
		Unit: `systemd-fsck@dev-disk-by\x2duuid-4DE9\x2d3F40.service`, DesiredState: "running", Recover: true,
	}}
	data, err := renderWatchdogPolicy(want, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/targets.conf"
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := readWatchdogTargets(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("policy = %#v, want %#v", got, want)
	}
}

// Warn records a warning message without formatting it through the no-op logger.
func (l *warningCaptureLogger) Warn(message string, _ ...any) {
	l.warnings = append(l.warnings, message)
}

// newTestManager injects a real token verifier and recording command runner.
func newTestManager(t *testing.T, roles []string) (*manager, string) {
	t.Helper()
	verifier, token := authtokentest.MustIssueAccessToken(t, roles)
	policyPath := t.TempDir() + "/targets.conf"
	if err := os.WriteFile(policyPath, []byte("[watchdog]\nunits=\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &manager{
		verifier: verifier, client: &messagingtest.RecordingClient{AuthUsername: "tester"},
		validator: validator.New(validator.WithRequiredStructEnabled()), runner: &hostcommandtest.RecordingRunner{},
		policyPath: policyPath,
		logger:     &warningCaptureLogger{Logger: sharedlogger.NewNop()}, jobs: make(chan commandJob, 1), ctx: context.Background(),
	}, token
}

// mustWatchdogUpdate executes one successful policy update through the worker.
func mustWatchdogUpdate(t *testing.T) (*manager, *serviceInventoryRunner, contract.WatchdogTarget) {
	t.Helper()
	m, token := newTestManager(t, []string{"admin"})
	runner := &serviceInventoryRunner{}
	m.runner = runner
	if err := os.WriteFile(m.policyPath, []byte("[watchdog]\nunits=ssh.service\n\n[unit.ssh.service]\nexpected_state=running\nrecover=true\ncritical=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.ctx = ctx
	done := make(chan struct{})
	go func() {
		defer close(done)
		m.work(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	target := contract.WatchdogTarget{Unit: "ssh.service", DesiredState: "stopped", ExpectedEnablement: "enabled"}
	response, err := m.watchdogUpdate(ctx,
		messagingtest.MustEnvelope(t, contract.WatchdogUpdateRequest{AccessToken: token, Targets: []contract.WatchdogTarget{target}}))
	if err != nil || !response.(contract.ActionResponse).Completed {
		t.Fatalf("Watchdog update = %#v, %v", response, err)
	}
	return m, runner, target
}

// Requirements: services-manager/SR-001.
func TestListRequiresAdministratorRole(t *testing.T) {
	m, token := newTestManager(t, []string{"lite-nas-security"})
	_, err := m.list(context.Background(), messagingtest.MustEnvelope(t, contract.ListRequest{AccessToken: token}))
	if err == nil {
		t.Fatal("security officer listed services")
	}
}

// Requirements: services-manager/SR-001.
func TestDecodeLogsAuthorizationRejection(t *testing.T) {
	t.Parallel()
	m, token := newTestManager(t, []string{"lite-nas-security"})
	_, _ = decode(context.Background(), m, messagingtest.MustEnvelope(t, contract.ListRequest{AccessToken: token}),
		func(request contract.ListRequest) string { return request.AccessToken })
	logger := m.logger.(*warningCaptureLogger)
	if len(logger.warnings) != 1 || logger.warnings[0] != "security_audit event=authorization_denied" {
		t.Fatalf("audit warnings = %v", logger.warnings)
	}
}

// Requirements: services-manager/SR-002.
func TestActionRejectsOptionShapedUnit(t *testing.T) {
	m, token := newTestManager(t, []string{"admin"})
	_, err := m.action(context.Background(), messagingtest.MustEnvelope(t, contract.ActionRequest{AccessToken: token, Unit: "--host=evil.service"}), "start")
	if err == nil {
		t.Fatal("option-shaped unit accepted")
	}
}

// Requirements: services-manager/FR-002, services-manager/SR-001.
func TestActionRunsForAdministrator(t *testing.T) {
	m, token := newTestManager(t, []string{"admin"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.work(ctx)
	response, err := m.action(context.Background(), messagingtest.MustEnvelope(t, contract.ActionRequest{AccessToken: token, Unit: "ssh.service"}), "start")
	if err != nil || !response.(contract.ActionResponse).Completed {
		t.Fatalf("action = %#v, %v", response, err)
	}
}

// TestActionRejectsTokenDeniedByAuth covers live revocation enforcement.
func TestActionRejectsTokenDeniedByAuth(t *testing.T) {
	m, token := newTestManager(t, []string{"admin"})
	m.client = &messagingtest.RecordingClient{}
	_, err := m.action(t.Context(), messagingtest.MustEnvelope(t, contract.ActionRequest{AccessToken: token, Unit: "ssh.service"}), "start")
	if err == nil {
		t.Fatal("Auth-denied token accepted")
	}
}

// Requirements: services-manager/FR-002, services-manager/IR-001.
func TestExecuteUsesDirectSystemctlCommand(t *testing.T) {
	m, _ := newTestManager(t, []string{"admin"})
	runner := m.runner.(*hostcommandtest.RecordingRunner)
	m.execute(commandJob{ctx: context.Background(), action: "restart", unit: "ssh.service"})
	want := []string{"--system", "restart", "--", "ssh.service"}
	if runner.Name != "/usr/bin/systemctl" || !reflect.DeepEqual(runner.Args, want) {
		t.Fatalf("command = %q %v", runner.Name, runner.Args)
	}
}

// Requirements: services-manager/FR-002, services-manager/IR-001.
func TestExecuteUsesSystemctlForEnable(t *testing.T) {
	m, _ := newTestManager(t, []string{"admin"})
	m.execute(commandJob{ctx: context.Background(), action: "enable", unit: "ssh.service"})
	runner := m.runner.(*hostcommandtest.RecordingRunner)
	want := []string{"--system", "enable", "--", "ssh.service"}
	if runner.Name != "/usr/bin/systemctl" || !reflect.DeepEqual(runner.Args, want) {
		t.Fatalf("command = %q %v", runner.Name, runner.Args)
	}
}

// Requirements: services-manager/FR-003.
func TestWatchdogTargetGetReadsPersistedPolicy(t *testing.T) {
	m, token := newTestManager(t, []string{"admin"})
	want := []contract.WatchdogTarget{{Unit: "ssh.service", DesiredState: "running", Recover: true}}
	if err := os.WriteFile(m.policyPath, []byte("[watchdog]\nunits=ssh.service\n\n[unit.ssh.service]\nexpected_state=running\nrecover=true\ncritical=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.ctx = ctx
	go m.work(ctx)
	response, err := m.watchdogGet(ctx,
		messagingtest.MustEnvelope(t, contract.WatchdogGetRequest{AccessToken: token}))
	if err != nil || !reflect.DeepEqual(response.(contract.WatchdogTargetsResponse).Targets, want) {
		t.Fatalf("response=%#v error=%v", response, err)
	}
}

// Requirements: services-manager/FR-003, services-manager/SR-002.
func TestWatchdogTargetUpdatePersistsValidatedTargets(t *testing.T) {
	m, _, want := mustWatchdogUpdate(t)
	persisted, err := readWatchdogTargets(m.policyPath)
	if err != nil || !reflect.DeepEqual(persisted, []contract.WatchdogTarget{want}) {
		t.Fatalf("persisted policy = %#v, error=%v", persisted, err)
	}
}

// Requirements: services-manager/FR-003.
func TestWatchdogTargetUpdateRestartsWatchdogThroughWorker(t *testing.T) {
	_, runner, _ := mustWatchdogUpdate(t)
	if !reflect.DeepEqual(runner.calls[len(runner.calls)-1].args,
		[]string{"--system", "restart", "--", watchdogUnit}) {
		t.Fatalf("Watchdog restart command = %#v", runner.calls[len(runner.calls)-1])
	}
}

// Requirements: services-manager/FR-003.
func TestWatchdogTargetUpdatePreservesInternalCriticality(t *testing.T) {
	m, _, _ := mustWatchdogUpdate(t)
	policy, err := loadWatchdogPolicy(m.policyPath)
	if err != nil || len(policy) != 1 || !policy[0].Critical {
		t.Fatalf("critical policy = %#v, error=%v", policy, err)
	}
}

// Requirements: services-manager/FR-003.
func TestWatchdogTargetUpdateRollsBackWhenRestartFails(t *testing.T) {
	m, token := newTestManager(t, []string{"admin"})
	original := "[watchdog]\nunits=ssh.service\n\n[unit.ssh.service]\nexpected_state=running\nrecover=true\ncritical=true\n"
	if err := os.WriteFile(m.policyPath, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	runner := &serviceInventoryRunner{restartErr: context.DeadlineExceeded}
	m.runner = runner
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m.ctx = ctx
	go m.work(ctx)
	_, err := m.watchdogUpdate(ctx,
		messagingtest.MustEnvelope(t, contract.WatchdogUpdateRequest{
			AccessToken: token,
			Targets:     []contract.WatchdogTarget{{Unit: "ssh.service", DesiredState: "stopped", Recover: false}},
		}))
	if err == nil {
		t.Fatal("restart failure was reported as success")
	}
	persisted, readErr := os.ReadFile(m.policyPath)
	if readErr != nil || string(persisted) != original {
		t.Fatalf("policy after rollback = %q, read error=%v", persisted, readErr)
	}
}

// Requirements: services-manager/SR-002.
func TestWatchdogTargetUpdateRejectsInvalidUnitBeforeInventory(t *testing.T) {
	m, token := newTestManager(t, []string{"admin"})
	response, err := m.watchdogUpdate(context.Background(),
		messagingtest.MustEnvelope(t, contract.WatchdogUpdateRequest{
			AccessToken: token,
			Targets:     []contract.WatchdogTarget{{Unit: "--invalid.service", DesiredState: "running"}},
		}))
	if err == nil || response != nil {
		t.Fatalf("response=%#v error=%v", response, err)
	}
}

// Requirements: services-manager/FR-001.
func TestParseServicesReturnsServiceState(t *testing.T) {
	services, err := parseServices([]byte("ssh.service loaded active running OpenSSH server\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(services) != 1 || services[0].Name != "ssh.service" || services[0].Description != "OpenSSH server" {
		t.Fatalf("services = %#v", services)
	}
}

// Requirements: services-manager/FR-001.
func TestMergeServiceFilesIncludesDisabledService(t *testing.T) {
	services, err := mergeServiceFiles(nil, []byte("cups.service disabled enabled\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(services) != 1 || services[0].Name != "cups.service" || services[0].EnabledState != "disabled" {
		t.Fatalf("services = %#v", services)
	}
}
