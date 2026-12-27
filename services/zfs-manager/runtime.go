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
	contract "lite-nas/shared/contracts/zfsmanager"
	"lite-nas/shared/fileio"
	"lite-nas/shared/logger"
	"lite-nas/shared/messaging"
	"lite-nas/shared/modules"
	"lite-nas/shared/roleauth"
	"lite-nas/shared/workers"
)

// zfsOps is the injectable host ZFS command boundary.
type zfsOps interface {
	list(context.Context) ([]contract.Item, error)
	create(context.Context, contract.CreateRequest) error
	remove(context.Context, contract.DeleteRequest) error
	set(context.Context, contract.SetRequest) error
}

// job carries a validated operation to the single ZFS worker.
type job struct {
	ctx    context.Context
	kind   string
	value  any
	result chan result
}

// result carries the completed operation back to its RPC callback.
type result struct {
	value any
	err   error
}

// authIntent asks the outbound worker to validate one live access token.
type authIntent struct {
	ctx    context.Context
	token  string
	result chan authResult
}

// authResult carries verified claims or an authorization error.
type authResult struct {
	claims authtoken.AccessClaims
	err    error
}

// manager owns two bounded work queues. RPC callbacks produce authRequests
// (capacity 32) for the outbound NATS worker and jobs (capacity 32) for the
// ZFS worker. Neither channel closes while callbacks can still send; shutdown
// cancels new sends and explicitly reports pending work before workers exit.
type manager struct {
	verifier     authtoken.Verifier
	client       messaging.Client
	validator    *validator.Validate
	zfs          zfsOps
	jobs         chan job
	authRequests chan authIntent
	ctx          context.Context
	log          logger.Logger
}

// run loads the read-only mounted configuration and starts the ZFS RPC server.
// The injected runner is the sole boundary for privileged host ZFS commands.
func run(ctx context.Context) error {
	return runWithDependencies(ctx, "/etc/lite-nas/zfs-manager.conf", modules.NewCoreClientServerInfra, zfsRunner{})
}

// runWithDependencies makes messaging and command execution replaceable in tests.
func runWithDependencies(ctx context.Context, configPath string, infraFactory modules.CoreInfraConstructor, zfs zfsOps) error {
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
	infra, err := infraFactory(sharedcontracts.ServiceZFSManager, cfg.Logging, cfg.Messaging)
	if err != nil {
		return err
	}
	defer infra.Close()
	m := &manager{verifier: verifier, client: infra.Client, validator: validator.New(validator.WithRequiredStructEnabled()), zfs: zfs, jobs: make(chan job, 32), authRequests: make(chan authIntent, 32), ctx: ctx, log: infra.Logger}
	if err := m.register(infra.Server); err != nil {
		return err
	}
	done := make(chan struct{})
	authDone := make(chan struct{})
	workers.NewBaseWorker(func(workerCtx context.Context) { defer close(done); m.work(workerCtx) }).Start(ctx)
	workers.NewBaseWorker(func(workerCtx context.Context) { defer close(authDone); m.workOutbound(workerCtx) }).Start(ctx)
	infra.Logger.Info("ZFS manager started")
	<-ctx.Done()
	if err := infra.Server.Drain(); err != nil {
		infra.Logger.Error("ZFS manager drain failed", "error", err)
	}
	<-done
	<-authDone
	return ctx.Err()
}

// register binds fixed RPC subjects to validated requests.
func (m *manager) register(server messaging.Server) error {
	for _, entry := range []struct{ subject, kind string }{{contract.ListSubject, "list"}, {contract.CreateSubject, "create"}, {contract.DeleteSubject, "delete"}, {contract.SetSubject, "set"}} {
		kind := entry.kind
		if err := server.RegisterRPC(entry.subject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
			return m.handle(ctx, envelope, kind)
		}); err != nil {
			return err
		}
	}
	return nil
}

// decode validates the full JSON envelope and a live administrator token.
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
	claims, err := m.verifyLive(ctx, token(request))
	if err != nil || !roleauth.HasAnyRole(claims.Roles, roleauth.AdministratorRoles()) {
		if m.log != nil {
			m.log.Warn("security_audit event=authorization_denied")
		}
		return request, fmt.Errorf("administrator role required")
	}
	return request, nil
}

// verifyLive sends a bounded token-validation intent to the outbound worker.
func (m *manager) verifyLive(ctx context.Context, token string) (authtoken.AccessClaims, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	stop := context.AfterFunc(m.ctx, cancel)
	defer stop()
	intent := authIntent{ctx: requestCtx, token: token, result: make(chan authResult, 1)}
	select {
	case m.authRequests <- intent:
	case <-requestCtx.Done():
		return authtoken.AccessClaims{}, requestCtx.Err()
	case <-m.ctx.Done():
		return authtoken.AccessClaims{}, m.ctx.Err()
	}
	select {
	case result := <-intent.result:
		return result.claims, result.err
	case <-requestCtx.Done():
		return authtoken.AccessClaims{}, requestCtx.Err()
	case <-m.ctx.Done():
		return authtoken.AccessClaims{}, m.ctx.Err()
	}
}

// workOutbound is the sole NATS client consumer; callbacks own the producers.
func (m *manager) workOutbound(ctx context.Context) {
	for {
		select {
		case intent := <-m.authRequests:
			if ctx.Err() != nil {
				intent.result <- authResult{err: ctx.Err()}
				continue
			}
			claims, err := authtoken.VerifyLive(intent.ctx, m.client, m.verifier, intent.token)
			intent.result <- authResult{claims: claims, err: err}
		case <-ctx.Done():
			for {
				select {
				case intent := <-m.authRequests:
					intent.result <- authResult{err: ctx.Err()}
				default:
					return
				}
			}
		}
	}
}

// handle checks one transport payload before enqueuing ZFS work.
func (m *manager) handle(ctx context.Context, envelope messaging.Envelope, kind string) (any, error) {
	switch kind {
	case "list":
		request, err := decode(ctx, m, envelope, func(r contract.ListRequest) string { return r.AccessToken })
		if err != nil {
			return nil, err
		}
		return m.submit(ctx, kind, request)
	case "create":
		request, err := decode(ctx, m, envelope, func(r contract.CreateRequest) string { return r.AccessToken })
		if err != nil {
			return nil, err
		}
		return m.submit(ctx, kind, request)
	case "delete":
		request, err := decode(ctx, m, envelope, func(r contract.DeleteRequest) string { return r.AccessToken })
		if err != nil {
			return nil, err
		}
		return m.submit(ctx, kind, request)
	case "set":
		request, err := decode(ctx, m, envelope, func(r contract.SetRequest) string { return r.AccessToken })
		if err != nil {
			return nil, err
		}
		return m.submit(ctx, kind, request)
	default:
		return nil, fmt.Errorf("unsupported ZFS action")
	}
}

// submit applies bounded queue backpressure and request cancellation.
func (m *manager) submit(ctx context.Context, kind string, value any) (any, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	stop := context.AfterFunc(m.ctx, cancel)
	defer stop()
	work := job{ctx: requestCtx, kind: kind, value: value, result: make(chan result, 1)}
	select {
	case m.jobs <- work:
	case <-requestCtx.Done():
		return nil, requestCtx.Err()
	case <-m.ctx.Done():
		return nil, m.ctx.Err()
	}
	select {
	case outcome := <-work.result:
		return outcome.value, outcome.err
	case <-requestCtx.Done():
		return nil, requestCtx.Err()
	case <-m.ctx.Done():
		return nil, m.ctx.Err()
	}
}

// work serializes operations and reports cancellation for pending jobs on shutdown.
func (m *manager) work(ctx context.Context) {
	for {
		select {
		case work := <-m.jobs:
			if ctx.Err() != nil {
				work.result <- result{err: ctx.Err()}
			} else {
				work.result <- m.execute(work)
			}
		case <-ctx.Done():
			for {
				select {
				case work := <-m.jobs:
					work.result <- result{err: ctx.Err()}
				default:
					return
				}
			}
		}
	}
}

// execute dispatches one previously validated ZFS request.
func (m *manager) execute(work job) result {
	if err := work.ctx.Err(); err != nil {
		return result{err: err}
	}
	switch request := work.value.(type) {
	case contract.ListRequest:
		items, err := m.zfs.list(work.ctx)
		return result{value: contract.ListResponse{Items: items}, err: err}
	case contract.CreateRequest:
		err := m.zfs.create(work.ctx, request)
		return result{value: contract.ActionResponse{Completed: err == nil}, err: err}
	case contract.DeleteRequest:
		err := m.zfs.remove(work.ctx, request)
		return result{value: contract.ActionResponse{Completed: err == nil}, err: err}
	case contract.SetRequest:
		err := m.zfs.set(work.ctx, request)
		return result{value: contract.ActionResponse{Completed: err == nil}, err: err}
	default:
		return result{err: fmt.Errorf("invalid ZFS request")}
	}
}
