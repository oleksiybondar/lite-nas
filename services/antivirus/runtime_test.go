package main

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"

	backgroundtasks "lite-nas/shared/backgroundtasks"
	backgroundtaskscontract "lite-nas/shared/contracts/backgroundtasks"
	loggingcontract "lite-nas/shared/contracts/loggingmanager"
	mountcontract "lite-nas/shared/contracts/mountmonitor"
	securitycontract "lite-nas/shared/contracts/securityloggingmanager"
	"lite-nas/shared/loggingmanager/enum"
	"lite-nas/shared/messaging"
	"lite-nas/shared/mountinfo"
	"lite-nas/shared/testutil/loggingmanagertest"
)

// recordingAlertPublisher captures the alert destination used by publication tests.
type recordingAlertPublisher struct {
	messaging.Client
	subject  string
	message  string
	mitigate string
	severity enum.Severity
	status   enum.Status
}

// Publish records the destination without requiring a live NATS connection.
func (publisher *recordingAlertPublisher) Publish(_ context.Context, subject string, value any) error {
	publisher.subject = subject
	if alert, ok := value.(loggingcontract.AlertPayload); ok {
		publisher.message = alert.Message
		publisher.mitigate = alert.Mitigate
		publisher.severity = alert.Severity
	}
	return nil
}

// Request records the state transition and accepts it for publication tests.
func (publisher *recordingAlertPublisher) Request(_ context.Context, _ string, value any, response any) error {
	if update, ok := value.(loggingcontract.UpdateAlertStateInput); ok {
		publisher.status = update.Status
	}
	if ack, ok := response.(*loggingcontract.OKResponse); ok {
		ack.OK = true
	}
	return nil
}

// mustPublishScanResult records the expected successful result publication.
func mustPublishScanResult(t *testing.T, status scanStatus) *recordingAlertPublisher {
	t.Helper()
	client := &recordingAlertPublisher{}
	alertSent := false
	result := scanResult{mount: mountinfo.Record{ID: 704, Point: "/mnt/usb"}, status: status}
	if err := publishScanResult(context.Background(), result, &alertSent, client); err != nil {
		t.Fatalf("publishScanResult() error = %v", err)
	}
	return client
}

// mustReceiveScanResult receives one expected reporter result.
func mustReceiveScanResult(t *testing.T, effects <-chan scanResult) scanResult {
	t.Helper()
	select {
	case result := <-effects:
		return result
	case <-time.After(time.Second):
		t.Fatal("scan result was not queued")
		return scanResult{}
	}
}

// Requirements: security-monitoring/FR-003.
func TestCleanScanPublishesNormalInformationalEvent(t *testing.T) {
	t.Parallel()
	client := mustPublishScanResult(t, scanClean)
	if client.status != enum.StatusNormal {
		t.Fatalf("clean scan status = %q", client.status)
	}
}

// Requirements: security-monitoring/FR-003.
func TestCleanScanUsesInformationalSeverity(t *testing.T) {
	t.Parallel()
	client := mustPublishScanResult(t, scanClean)
	if client.severity != enum.SeverityInfo {
		t.Fatalf("clean scan severity = %q", client.severity)
	}
}

// Requirements: security-monitoring/FR-003.
func TestMalwareUsesErrorSeverity(t *testing.T) {
	t.Parallel()
	client := mustPublishScanResult(t, scanInfected)
	if client.severity != enum.SeverityError {
		t.Fatalf("malware severity = %q", client.severity)
	}
}

// Requirements: security-monitoring/FR-003.
func TestIncompleteScanUsesWarningSeverity(t *testing.T) {
	t.Parallel()
	client := mustPublishScanResult(t, scanIncomplete)
	if client.severity != enum.SeverityWarning {
		t.Fatalf("incomplete scan severity = %q", client.severity)
	}
}

// TestScanGuidanceMatchesOutcome verifies only findings needing operator work include mitigation guidance.
func TestScanGuidanceMatchesOutcome(t *testing.T) {
	for _, test := range []struct {
		status       scanStatus
		wantGuidance bool
	}{
		{status: scanInfected, wantGuidance: true},
		{status: scanIncomplete, wantGuidance: true},
		{status: scanClean, wantGuidance: false},
	} {
		t.Run(string(test.status), func(t *testing.T) {
			client := mustPublishScanResult(t, test.status)
			if (client.mitigate != "") != test.wantGuidance {
				t.Fatalf("mitigation guidance = %q", client.mitigate)
			}
		})
	}
}

// Requirements: security-monitoring/FR-008.
// TestOnDemandInfectedScanQueuesAReporterResult verifies task completion enters the existing result pipeline.
func TestOnDemandInfectedScanQueuesAReporterResult(t *testing.T) {
	exitCode := 1
	result := scanTaskResult(mountinfo.Record{ID: 704, Point: "/mnt/usb"}, "/mnt/usb/photos",
		backgroundtasks.Snapshot{ID: "scheduled-task", State: backgroundtasks.StateFailed, ExitCode: &exitCode, Output: "FOUND"})
	if got := result.status; got != scanInfected {
		t.Fatalf("queued scan status = %q, want %q", got, scanInfected)
	}
}

// Requirements: security-monitoring/FR-008.
// TestCancelledOnDemandScanQueuesItsCancellation verifies cancellation is accounted for by the reporter.
func TestCancelledOnDemandScanQueuesItsCancellation(t *testing.T) {
	result := scanTaskResult(mountinfo.Record{ID: 704, Point: "/mnt/usb"}, "/mnt/usb/photos",
		backgroundtasks.Snapshot{ID: "scheduled-task", State: backgroundtasks.StateCancelled})
	if got := result.status; got != scanCancelled {
		t.Fatalf("queued scan status = %q, want %q", got, scanCancelled)
	}
}

// Requirements: security-monitoring/FR-003.
func TestScanEventIDMatchesLoggingManagerContract(t *testing.T) {
	t.Parallel()
	eventID := newScanEventID()
	loggingmanagertest.MustValidateEventID(t, eventID)
}

// Requirements: security-monitoring/FR-003.
func TestIncompleteScanAlertUsesSecurityLoggingManager(t *testing.T) {
	t.Parallel()
	client := mustPublishScanResult(t, scanIncomplete)
	if client.subject != securitycontract.AlertSubject {
		t.Fatalf("alert subject = %q, want %q", client.subject, securitycontract.AlertSubject)
	}
}

// Requirements: security-monitoring/FR-003.
func TestIncompleteScanAlertExplainsFailure(t *testing.T) {
	t.Parallel()
	client := &recordingAlertPublisher{}
	alertSent := false
	result := scanResult{
		mount:  mountinfo.Record{ID: 704, Point: "/mnt/usb"},
		status: scanIncomplete, err: errors.New("clamscan exited with status 2"),
	}
	if err := publishScanResult(context.Background(), result, &alertSent, client); err != nil {
		t.Fatalf("publishScanResult() error = %v", err)
	}
	if !strings.Contains(client.message, "clamscan exited with status 2") {
		t.Fatalf("alert message = %q", client.message)
	}
}

// Requirements: security-monitoring/FR-003.
func TestEligibleMountRejectsPrefixSibling(t *testing.T) {
	t.Parallel()
	cfg := antivirusConfig{FSTypes: map[string]bool{"vfat": true}, MountPrefixes: []string{"/media/usb"}}
	mount := mountinfo.Record{ID: 4, Point: "/media/usb-evil/data", FSType: "vfat"}
	if eligibleMount(cfg, mount) {
		t.Fatal("prefix sibling was eligible")
	}
}

// Requirements: security-monitoring/FR-003.
func TestEligibleMountAcceptsAllowlistedFilesystem(t *testing.T) {
	t.Parallel()
	cfg := antivirusConfig{FSTypes: map[string]bool{"vfat": true}, MountPrefixes: []string{"/media"}}
	mount := mountinfo.Record{ID: 4, Point: "/media/usb", FSType: "vfat"}
	if !eligibleMount(cfg, mount) {
		t.Fatal("eligible mount was rejected")
	}
}

// Requirements: security-monitoring/FR-003.
func TestEligibleMountRejectsExcludedDockerPath(t *testing.T) {
	t.Parallel()
	cfg := antivirusConfig{
		FSTypes: map[string]bool{"zfs": true}, MountPrefixes: []string{"/var/lib/docker"},
		ExcludedMountPrefixes: []string{"/var/lib/docker/zfs/graph"},
	}
	mount := mountinfo.Record{ID: 4, Point: "/var/lib/docker/zfs/graph/2aff85a0", FSType: "zfs"}
	if eligibleMount(cfg, mount) {
		t.Fatal("excluded Docker mount was eligible")
	}
}

// Requirements: security-monitoring/FR-003.
func TestFindMountByIdentityUsesReceiverNamespaceMountID(t *testing.T) {
	t.Parallel()
	event := mountcontract.LifecycleEvent{
		MountID: 4, MountPoint: "/media/usb", Source: "/dev/sdb1", FSType: "vfat",
	}
	mounts := map[uint64]mountinfo.Record{
		704: {ID: 704, Point: event.MountPoint, Source: event.Source, FSType: event.FSType},
	}

	got, found := findMountByIdentity(mounts, event)
	if !found || got.ID != 704 {
		t.Fatalf("findMountByIdentity() = (%+v, %t), want receiver mount ID 704", got, found)
	}
}

// Requirements: security-monitoring/FR-003.
func TestDecodeMountEventRejectsUnknownField(t *testing.T) {
	t.Parallel()
	payload := []byte(`{"version":1,"event_id":"m1","action":"mounted","mount_id":4,"mount_point":"/media/usb","source":"/dev/sdb1","fs_type":"vfat","observed_at":"2026-10-26T18:00:00Z","unexpected":true}`)
	_, err := decodeMountEvent(messaging.Envelope{Payload: payload}, validator.New())
	if err == nil {
		t.Fatal("unknown NATS field accepted")
	}
}

// Requirements: security-monitoring/FR-003.
func TestDecodeMountEventRejectsOversize(t *testing.T) {
	t.Parallel()
	_, err := decodeMountEvent(messaging.Envelope{Payload: make([]byte, maxMountEventBytes+1)}, validator.New())
	if err == nil {
		t.Fatal("oversized NATS payload accepted")
	}
}

// Requirements: security-monitoring/FR-003.
func TestExecTaskSpecMapsHostAbsoluteFolderToContainerPath(t *testing.T) {
	t.Parallel()
	spec, err := execTaskSpec(mountinfo.Record{ID: 704, Point: "/mnt"}, "/mnt/data", "/mnt/host", time.Minute)
	if err != nil {
		t.Fatalf("execTaskSpec() error = %v", err)
	}
	if got := spec.Args[len(spec.Args)-1]; got != "/mnt/host/mnt/data" {
		t.Fatalf("scanner folder argument = %q, want /mnt/host/mnt/data", got)
	}
}

// Requirements: security-monitoring/FR-003.
func TestScanMountCancelsDisappearedMount(t *testing.T) {
	t.Parallel()
	result := scanMount(context.Background(), mountinfo.Record{ID: 0, Point: "/tmp", FSType: "vfat"}, "/", 1)
	if result.status != scanCancelled {
		t.Fatalf("status = %s", result.status)
	}
}

// TestReadableEventID verifies the producer's domain prefix and decimal counter.
func TestReadableEventID(t *testing.T) {
	t.Parallel()
	if got := newScanEventID(); !regexp.MustCompile(`^secav_[0-9]{8}$`).MatchString(got) {
		t.Fatalf("unexpected event ID: %q", got)
	}
}

// TestParseBusctlStringReadsTypedString verifies the D-Bus string output format.
func TestParseBusctlStringReadsTypedString(t *testing.T) {
	t.Parallel()
	value, err := parseBusctlString([]byte(`s "active"`))
	if err != nil || value != "active" {
		t.Fatalf("parseBusctlString() = %q, %v; want %q, nil", value, err, "active")
	}
}

// TestParseBusctlStringRejectsOtherSignatures verifies non-string D-Bus output is rejected.
func TestParseBusctlStringRejectsOtherSignatures(t *testing.T) {
	t.Parallel()
	if _, err := parseBusctlString([]byte("u 1")); err == nil {
		t.Fatal("parseBusctlString() accepted non-string output")
	}
}

// Requirements: security-monitoring/IR-003.
func TestSignatureUpdateTaskSpecPreservesManualAttribution(t *testing.T) {
	t.Parallel()
	spec := signatureUpdateTaskSpec("alice")
	got := struct {
		Kind            string
		Name            string
		Args            []string
		Source          string
		RequestedBy     string
		Timeout         time.Duration
		HasAfterSuccess bool
	}{
		Kind: spec.Kind, Name: spec.Name, Args: spec.Args, Source: spec.Source,
		RequestedBy: spec.RequestedBy, Timeout: spec.Timeout, HasAfterSuccess: spec.AfterSuccess != nil,
	}
	want := struct {
		Kind            string
		Name            string
		Args            []string
		Source          string
		RequestedBy     string
		Timeout         time.Duration
		HasAfterSuccess bool
	}{
		Kind: signatureUpdateTaskKind, Name: sudoBinary,
		Args: []string{
			"-n", busctlBinary, "--system", "--no-pager",
			"call", systemdBusName, systemdManagerPath, systemdManagerInterface,
			"StartUnit", "ss", updateUnitName, "replace",
		},
		Source: backgroundtasks.SourceUser, RequestedBy: "alice",
		Timeout: signatureUpdateTimeout, HasAfterSuccess: true,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("signatureUpdateTaskSpec() = %+v, want %+v", got, want)
	}
}

// Requirements: security-monitoring/IR-003.
func TestAntivirusStatusResponseIncludesSignatureUpdateMetadata(t *testing.T) {
	t.Parallel()
	startedAt := time.Date(2026, time.November, 26, 17, 0, 0, 0, time.UTC)
	snapshot := backgroundtasks.Snapshot{
		ID: "0123456789abcdef0123456789abcdef", Kind: signatureUpdateTaskKind,
		Source: backgroundtasks.SourceUser, RequestedBy: "alice",
		State: backgroundtasks.StateQueued, StartedAt: startedAt, UpdatedAt: startedAt, Output: "",
	}
	got := antivirusStatusResponse(snapshot, "/mnt/host")
	want := backgroundtaskscontract.StatusCheckResponse{
		TaskID: snapshot.ID, Kind: signatureUpdateTaskKind, Source: backgroundtasks.SourceUser,
		RequestedBy: "alice", State: "queued", StartedAt: startedAt, UpdatedAt: startedAt, Output: "",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("antivirusStatusResponse() = %+v, want %+v", got, want)
	}
}
