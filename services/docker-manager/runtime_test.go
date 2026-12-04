package main

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/go-playground/validator/v10"

	contract "lite-nas/shared/contracts/dockermanager"
	"lite-nas/shared/messaging"
	"lite-nas/shared/testutil/authtokentest"
	"lite-nas/shared/testutil/hostmanagertest"
	"lite-nas/shared/testutil/messagingtest"
)

// recordingDocker records operations after authorization and queue processing.
type recordingDocker struct{ actionName, id string }

// containers returns one stopped fixture container.
func (d *recordingDocker) containers(context.Context) ([]contract.Container, error) {
	return []contract.Container{{State: "exited"}}, nil
}

// images returns one fixture image.
func (d *recordingDocker) images(context.Context) ([]contract.Image, error) {
	return []contract.Image{{Size: 123}}, nil
}

// networks returns an empty fixture inventory.
func (d *recordingDocker) networks(context.Context) ([]contract.Network, error) {
	return []contract.Network{}, nil
}

// action records a validated operation.
func (d *recordingDocker) action(_ context.Context, action, id string) error {
	d.actionName, d.id = action, id
	return nil
}

// create records an authorized container creation request.
func (d *recordingDocker) create(_ context.Context, request contract.CreateRequest) error {
	d.actionName, d.id = "create", request.Image
	return nil
}

// newTestManager supplies a real verifier and an in-memory Docker boundary.
func newTestManager(t *testing.T, roles []string) (*manager, string, *recordingDocker) {
	t.Helper()
	verifier, token := authtokentest.MustIssueAccessToken(t, roles)
	docker := &recordingDocker{}
	m := &manager{verifier: verifier, client: &messagingtest.RecordingClient{AuthUsername: "tester"}, validator: validator.New(validator.WithRequiredStructEnabled()), docker: docker, jobs: make(chan dockerJob, 1), ctx: context.Background()}
	return m, token, docker
}

// TestRunDrainsOnCancellation checks the worker and NATS shutdown path.
// Requirements: docker-manager/IR-001.
func TestRunDrainsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	server := &messagingtest.RecordingServer{}
	err := runWithDependencies(ctx, hostmanagertest.MustConfig(t), hostmanagertest.InfraFactory(server, &hostmanagertest.RecordingLogger{}), &recordingDocker{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("run error = %v", err)
	}
}

// TestRunRejectsMissingConfig checks the packaged config boundary.
// Requirements: docker-manager/IR-001.
func TestRunRejectsMissingConfig(t *testing.T) {
	err := runWithDependencies(t.Context(), t.TempDir()+"/missing.conf", nil, nil)
	if err == nil {
		t.Fatal("missing config was accepted")
	}
}

// TestRunReturnsRegistrationFailure checks the NATS registration boundary.
// Requirements: docker-manager/IR-001.
func TestRunReturnsRegistrationFailure(t *testing.T) {
	want := errors.New("registration failed")
	server := &messagingtest.RecordingServer{RegisterErr: want}
	err := runWithDependencies(t.Context(), hostmanagertest.MustConfig(t), hostmanagertest.InfraFactory(server, &hostmanagertest.RecordingLogger{}), &recordingDocker{})
	if !errors.Is(err, want) {
		t.Fatalf("run error = %v", err)
	}
}

// TestRunReportsDrainFailure checks that NATS shutdown errors are observable.
// Requirements: docker-manager/IR-001.
func TestRunReportsDrainFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	log := &hostmanagertest.RecordingLogger{}
	server := &messagingtest.RecordingServer{DrainErr: errors.New("drain failed")}
	_ = runWithDependencies(ctx, hostmanagertest.MustConfig(t), hostmanagertest.InfraFactory(server, log), &recordingDocker{})
	if len(log.Errors) != 1 {
		t.Fatalf("error logs = %v", log.Errors)
	}
}

// TestRegisterBindsEveryDockerRPC checks the fixed NATS subject set.
// Requirements: docker-manager/FR-001, docker-manager/FR-002, docker-manager/FR-003, docker-manager/FR-004.
func TestRegisterBindsEveryDockerRPC(t *testing.T) {
	m, _, _ := newTestManager(t, []string{"docker"})
	server := &messagingtest.RecordingServer{}
	if err := m.register(server); err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(server.Handlers))
	for subject := range server.Handlers {
		got = append(got, subject)
	}
	sort.Strings(got)
	want := []string{contract.ContainersSubject, contract.ImagesSubject, contract.NetworksSubject, contract.PruneNetworksSubject, contract.StartSubject, contract.StopSubject, contract.RemoveSubject, contract.DeleteImageSubject, contract.PruneContainersSubject, contract.PruneImagesSubject, contract.CreateSubject}
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("registered subjects = %v", got)
	}
}

// TestDockerRoleAuthorizesInventory verifies direct docker group access.
// Requirements: docker-manager/SR-001.
func TestDockerRoleAuthorizesInventory(t *testing.T) {
	m, token, _ := newTestManager(t, []string{"docker"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.work(ctx)
	response, err := m.handle(ctx, messagingtest.MustEnvelope(t, contract.ListRequest{AccessToken: token}), "containers")
	if err != nil || len(response.(contract.ContainersResponse).Containers) != 1 {
		t.Fatalf("inventory = %#v, %v", response, err)
	}
}

// TestCreateRejectsMalformedImageBeforeQueueing verifies the NATS create boundary.
// Requirements: docker-manager/FR-008, docker-manager/SR-002.
func TestCreateRejectsMalformedImageBeforeQueueing(t *testing.T) {
	m, token, docker := newTestManager(t, []string{"docker"})
	_, err := m.handle(t.Context(), messagingtest.MustEnvelope(t, contract.CreateRequest{AccessToken: token, Image: "--bad", RestartPolicy: "no"}), "create")
	if err == nil || docker.actionName != "" {
		t.Fatalf("invalid image reached Docker: error=%v action=%q", err, docker.actionName)
	}
}

// TestSudoRoleAuthorizesAction verifies sudo membership and full container IDs.
// Requirements: docker-manager/SR-001, docker-manager/FR-003.
func TestSudoRoleAuthorizesAction(t *testing.T) {
	m, token, docker := newTestManager(t, []string{"sudo"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go m.work(ctx)
	id := strings.Repeat("a", 64)
	_, err := m.handle(ctx, messagingtest.MustEnvelope(t, contract.ActionRequest{AccessToken: token, ID: id}), "stop")
	if err != nil || docker.actionName != "stop" || docker.id != id {
		t.Fatalf("action = %q %q, %v", docker.actionName, docker.id, err)
	}
}

// TestAdminRoleAloneCannotControlDocker preserves the explicit group boundary.
// Requirements: docker-manager/SR-001.
func TestAdminRoleAloneCannotControlDocker(t *testing.T) {
	m, token, _ := newTestManager(t, []string{"admin"})
	_, err := m.handle(t.Context(), messagingtest.MustEnvelope(t, contract.ListRequest{AccessToken: token}), "images")
	if err == nil {
		t.Fatal("admin without sudo or docker was authorized")
	}
}

// TestMalformedRPCIsRejectedBeforeQueueing verifies the NATS input boundary.
// Requirements: docker-manager/SR-002.
func TestMalformedRPCIsRejectedBeforeQueueing(t *testing.T) {
	m, _, _ := newTestManager(t, []string{"docker"})
	_, err := m.handle(t.Context(), messaging.Envelope{Payload: []byte(`{"access_token":"x","extra":true}`)}, "images")
	if err == nil {
		t.Fatal("unknown request field was accepted")
	}
}

// TestShortIDIsRejectedBeforeQueueing verifies the Docker path boundary.
// Requirements: docker-manager/SR-002.
func TestShortIDIsRejectedBeforeQueueing(t *testing.T) {
	m, token, _ := newTestManager(t, []string{"docker"})
	_, err := m.handle(t.Context(), messagingtest.MustEnvelope(t, contract.ActionRequest{AccessToken: token, ID: "abc"}), "remove")
	if err == nil {
		t.Fatal("short ID was accepted")
	}
}
