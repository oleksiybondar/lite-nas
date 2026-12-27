package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/go-playground/validator/v10"

	"lite-nas/shared/authtoken"
	"lite-nas/shared/config"
	sharedcontracts "lite-nas/shared/contracts"
	contract "lite-nas/shared/contracts/dockermanager"
	"lite-nas/shared/fileio"
	"lite-nas/shared/logger"
	"lite-nas/shared/messaging"
	"lite-nas/shared/modules"
	"lite-nas/shared/roleauth"
	"lite-nas/shared/workers"
)

const packagedConfigPath = "/etc/lite-nas/docker-manager.conf"

// dockerOps is the small, testable Docker API boundary.
type dockerOps interface {
	containers(context.Context) ([]contract.Container, error)
	images(context.Context) ([]contract.Image, error)
	networks(context.Context) ([]contract.Network, error)
	action(context.Context, string, string) error
	create(context.Context, contract.CreateRequest) error
}

// dockerJob joins one authenticated NATS request to its serialized Docker operation.
type dockerJob struct {
	ctx    context.Context
	action string
	id     string
	create *contract.CreateRequest
	result chan dockerResult
}

// dockerResult carries one operation outcome to its waiting RPC callback.
type dockerResult struct {
	value any
	err   error
}

// manager owns token authorization and a bounded Docker operation queue.
// RPC callbacks produce to jobs (capacity 32), and one worker consumes jobs.
// The channel is not closed while NATS callbacks may send; shutdown drains it.
type manager struct {
	verifier  authtoken.Verifier
	client    messaging.Client
	validator *validator.Validate
	docker    dockerOps
	jobs      chan dockerJob
	ctx       context.Context
	log       logger.Logger
}

// run starts Docker Manager with its read-only mounted configuration and local
// Docker socket. The socket grants host daemon control, so only the authorized
// RPC handlers may reach this client.
func run(ctx context.Context) error {
	return runWithDependencies(ctx, packagedConfigPath, modules.NewCoreClientServerInfra, newDockerClient(socketPath))
}

// runWithDependencies keeps configuration, messaging, and Docker access testable.
func runWithDependencies(ctx context.Context, configPath string, infraFactory modules.CoreInfraConstructor, docker dockerOps) error {
	reader, err := fileio.NewFileReader(configPath)
	if err != nil {
		return err
	}
	iniFile, err := config.LoadINI(reader)
	if err != nil {
		return err
	}
	cfg, err := config.LoadSharedAuthTokenConfig(iniFile)
	if err != nil {
		return err
	}
	certificate, err := os.ReadFile(cfg.AuthTokens.VerificationCert)
	if err != nil {
		return err
	}
	key, err := authtoken.ParseEd25519CertificatePublicKeyPEM(certificate)
	if err != nil {
		return err
	}
	verifier, err := authtoken.NewVerifier(authtoken.VerifierOptions{Issuer: cfg.AuthTokens.Issuer, Audience: cfg.AuthTokens.Audience, ClockSkew: cfg.AuthTokens.ClockSkew}, key)
	if err != nil {
		return err
	}
	infra, err := infraFactory(sharedcontracts.ServiceDockerManager, cfg.Logging, cfg.Messaging)
	if err != nil {
		return err
	}
	defer infra.Close()
	m := &manager{verifier: verifier, client: infra.Client, validator: validator.New(validator.WithRequiredStructEnabled()), docker: docker, jobs: make(chan dockerJob, 32), ctx: ctx, log: infra.Logger}
	if err := m.register(infra.Server); err != nil {
		return err
	}
	done := make(chan struct{})
	workers.NewBaseWorker(func(workerCtx context.Context) { defer close(done); m.work(workerCtx) }).Start(ctx)
	infra.Logger.Info("docker manager started")
	<-ctx.Done()
	if err := infra.Server.Drain(); err != nil {
		infra.Logger.Error("docker manager drain failed", "error", err)
	}
	<-done
	return ctx.Err()
}

// register binds the fixed Docker RPC subjects.
func (m *manager) register(server messaging.Server) error {
	for _, operation := range []struct{ subject, action string }{
		{contract.ContainersSubject, "containers"},
		{contract.ImagesSubject, "images"},
		{contract.NetworksSubject, "networks"},
		{contract.PruneNetworksSubject, "prune-networks"},
		{contract.StartSubject, "start"},
		{contract.StopSubject, "stop"},
		{contract.RemoveSubject, "remove"},
		{contract.DeleteImageSubject, "delete-image"},
		{contract.PruneContainersSubject, "prune-containers"},
		{contract.PruneImagesSubject, "prune-images"},
		{contract.CreateSubject, "create"},
	} {
		action := operation.action
		if err := server.RegisterRPC(operation.subject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
			return m.handle(ctx, envelope, action)
		}); err != nil {
			return err
		}
	}
	return nil
}

// decode validates the NATS payload and a live sudo or docker group token.
func decode[T any](ctx context.Context, m *manager, envelope messaging.Envelope, token func(T) string) (T, error) {
	var request T
	if len(envelope.Payload) > 16*1024 {
		return request, fmt.Errorf("request too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(envelope.Payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil {
		return request, err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return request, fmt.Errorf("unexpected trailing JSON")
	}
	if err := m.validator.Struct(request); err != nil {
		return request, err
	}
	claims, err := authtoken.VerifyLive(ctx, m.client, m.verifier, token(request))
	if err != nil || !roleauth.HasAnyRole(claims.Roles, []string{"sudo", "docker"}) {
		if m.log != nil {
			m.log.Warn("security_audit event=authorization_denied")
		}
		return request, fmt.Errorf("sudo or docker group required")
	}
	return request, nil
}

// handle authenticates a request before it enters the operation queue.
func (m *manager) handle(ctx context.Context, envelope messaging.Envelope, action string) (any, error) {
	id := ""
	if action == "create" {
		request, err := decode(ctx, m, envelope, func(r contract.CreateRequest) string { return r.AccessToken })
		if err != nil {
			return nil, err
		}
		if err := validateCreateRequest(request); err != nil {
			return nil, err
		}
		return m.submitCreate(ctx, request)
	}
	if action == "containers" || action == "images" || action == "networks" ||
		action == "prune-containers" || action == "prune-images" || action == "prune-networks" {
		if _, err := decode(ctx, m, envelope, func(r contract.ListRequest) string { return r.AccessToken }); err != nil {
			return nil, err
		}
	} else {
		request, err := decode(ctx, m, envelope, func(r contract.ActionRequest) string { return r.AccessToken })
		if err != nil {
			return nil, err
		}
		id = request.ID
		if action == "delete-image" && !fullImageID.MatchString(id) {
			return nil, fmt.Errorf("invalid image ID")
		}
		if action != "delete-image" && !fullContainerID.MatchString(id) {
			return nil, fmt.Errorf("invalid container ID")
		}
	}
	return m.submit(ctx, action, id)
}

// submit applies cancellation and backpressure to the owned worker queue.
func (m *manager) submit(ctx context.Context, action, id string) (any, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	job := dockerJob{ctx: requestCtx, action: action, id: id, result: make(chan dockerResult, 1)}
	select {
	case m.jobs <- job:
	case <-requestCtx.Done():
		return nil, requestCtx.Err()
	case <-m.ctx.Done():
		return nil, m.ctx.Err()
	}
	select {
	case result := <-job.result:
		return result.value, result.err
	case <-requestCtx.Done():
		return nil, requestCtx.Err()
	case <-m.ctx.Done():
		return nil, m.ctx.Err()
	}
}

// submitCreate places one validated create request on the bounded Docker queue.
func (m *manager) submitCreate(ctx context.Context, request contract.CreateRequest) (any, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	job := dockerJob{ctx: requestCtx, action: "create", create: &request, result: make(chan dockerResult, 1)}
	select {
	case m.jobs <- job:
	case <-requestCtx.Done():
		return nil, requestCtx.Err()
	case <-m.ctx.Done():
		return nil, m.ctx.Err()
	}
	select {
	case result := <-job.result:
		return result.value, result.err
	case <-requestCtx.Done():
		return nil, requestCtx.Err()
	case <-m.ctx.Done():
		return nil, m.ctx.Err()
	}
}

// work serializes operations and explicitly cancels pending jobs on shutdown.
func (m *manager) work(ctx context.Context) {
	for {
		select {
		case job := <-m.jobs:
			if ctx.Err() != nil {
				job.result <- dockerResult{err: ctx.Err()}
				continue
			}
			job.result <- m.execute(job)
		case <-ctx.Done():
			for {
				select {
				case job := <-m.jobs:
					job.result <- dockerResult{err: ctx.Err()}
				default:
					return
				}
			}
		}
	}
}

// execute invokes only the selected, validated Docker operation.
func (m *manager) execute(job dockerJob) dockerResult {
	if err := job.ctx.Err(); err != nil {
		return dockerResult{err: err}
	}
	switch job.action {
	case "containers":
		items, err := m.docker.containers(job.ctx)
		return dockerResult{value: contract.ContainersResponse{Containers: items}, err: err}
	case "images":
		items, err := m.docker.images(job.ctx)
		return dockerResult{value: contract.ImagesResponse{Images: items}, err: err}
	case "networks":
		items, err := m.docker.networks(job.ctx)
		if err != nil {
			return dockerResult{err: err}
		}
		return dockerResult{value: contract.NetworksResponse{Networks: items, HostInterfaces: hostInterfaces(items)}}
	case "create":
		err := m.docker.create(job.ctx, *job.create)
		return dockerResult{value: contract.ActionResponse{Completed: err == nil}, err: err}
	default:
		err := m.docker.action(job.ctx, job.action, job.id)
		return dockerResult{value: contract.ActionResponse{Completed: err == nil}, err: err}
	}
}
