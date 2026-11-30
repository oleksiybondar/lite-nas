package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"

	"lite-nas/shared/authtoken"
	"lite-nas/shared/config"
	sharedcontracts "lite-nas/shared/contracts"
	authcontract "lite-nas/shared/contracts/auth"
	contract "lite-nas/shared/contracts/usersmanager"
	"lite-nas/shared/fileio"
	"lite-nas/shared/logger"
	"lite-nas/shared/messaging"
	"lite-nas/shared/modules"
	"lite-nas/shared/roleauth"
	"lite-nas/shared/workers"
)

// accountOps is the injectable host account boundary.
type accountOps interface {
	inventory() (contract.ListResponse, error)
	regularTarget(string) (contract.User, error)
	create(context.Context, contract.CreateRequest) error
	remove(context.Context, string) error
	replaceGroups(context.Context, string, []string) error
	setPassword(string, string) error
}

// job carries a validated operation to the single Users Manager worker.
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
	kind   string
	token  string
	name   string
	result chan authResult
}

// authResult carries verified claims or an authorization error.
type authResult struct {
	claims authtoken.AccessClaims
	err    error
}

// manager owns two bounded work queues. RPC callbacks produce authRequests
// (capacity 32) for the outbound NATS worker and jobs (capacity 32) for the
// Users Manager worker. Neither channel closes while callbacks can still send; shutdown
// cancels new sends and explicitly reports pending work before workers exit.
type manager struct {
	verifier     authtoken.Verifier
	client       messaging.Client
	validator    *validator.Validate
	accounts     accountOps
	jobs         chan job
	authRequests chan authIntent
	ctx          context.Context
	log          logger.Logger
}

// run loads the read-only mounted configuration and starts the Users Manager RPC server.
// The injected manager is the sole boundary for privileged host account commands.
func run(ctx context.Context) error {
	return runWithDependencies(ctx, "/etc/lite-nas/users-manager.conf", modules.NewCoreClientServerInfra, newAccountManager())
}

// runWithDependencies makes messaging and command execution replaceable in tests.
func runWithDependencies(ctx context.Context, configPath string, infraFactory modules.CoreInfraConstructor, accounts accountOps) error {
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
	infra, err := infraFactory(sharedcontracts.ServiceUsersManager, cfg.Logging, cfg.Messaging)
	if err != nil {
		return err
	}
	defer infra.Close()
	m := &manager{verifier: verifier, client: infra.Client, validator: validator.New(validator.WithRequiredStructEnabled()), accounts: accounts, jobs: make(chan job, 32), authRequests: make(chan authIntent, 32), ctx: ctx, log: infra.Logger}
	if err := m.register(infra.Server); err != nil {
		return err
	}
	done := make(chan struct{})
	authDone := make(chan struct{})
	workers.NewBaseWorker(func(workerCtx context.Context) { defer close(done); m.work(workerCtx) }).Start(ctx)
	workers.NewBaseWorker(func(workerCtx context.Context) { defer close(authDone); m.workOutbound(workerCtx) }).Start(ctx)
	infra.Logger.Info("Users Manager started")
	<-ctx.Done()
	if err := infra.Server.Drain(); err != nil {
		infra.Logger.Error("Users Manager drain failed", "error", err)
	}
	<-done
	<-authDone
	return ctx.Err()
}

// register binds fixed RPC subjects to validated requests.
func (m *manager) register(server messaging.Server) error {
	for _, entry := range []struct{ subject, kind string }{{contract.ListSubject, "list"}, {contract.CreateSubject, "create"}, {contract.RemoveSubject, "remove"}, {contract.GroupsSubject, "groups"}, {contract.PasswordSubject, "password"}} {
		kind := entry.kind
		if err := server.RegisterRPC(entry.subject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
			value, err := m.handle(ctx, envelope, kind)
			if err != nil && m.log != nil {
				m.log.Error("Users Manager RPC failed", "action", kind, "error", err)
			}
			return value, err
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
	if err := validateAccountRequest(any(request)); err != nil {
		return request, err
	}
	claims, err := m.verifyLive(ctx, token(request))
	if err != nil || claims.Login == "" {
		if m.log != nil {
			m.log.Warn("security_audit event=authorization_denied")
		}
		return request, fmt.Errorf("administrator or security role required")
	}
	inventory, err := m.accounts.inventory()
	if err != nil {
		return request, err
	}
	authorized := false
	for _, user := range inventory.Users {
		if user.Name == claims.Login && roleauth.MatchesRequirement(user.Groups, roleauth.RequirementSecurity) {
			authorized = true
			break
		}
	}
	if !authorized {
		if m.log != nil {
			m.log.Warn("security_audit event=authorization_denied")
		}
		return request, fmt.Errorf("administrator or security role required")
	}
	return request, nil
}

// validateAccountRequest checks command-shaped operands before authorization or work.
func validateAccountRequest(request any) error {
	validName := func(name string) bool { return accountName.MatchString(name) && name != "root" }
	validPassword := func(password string) bool { return password != "" && !strings.ContainsAny(password, "\r\n\x00") }
	switch value := request.(type) {
	case contract.CreateRequest:
		if !validName(value.Name) || strings.ContainsAny(value.FullName, ":\r\n\x00") || !validPassword(value.Password) {
			return fmt.Errorf("invalid account creation input")
		}
	case contract.RemoveRequest:
		if !validName(value.Name) {
			return fmt.Errorf("invalid account name")
		}
	case contract.GroupsRequest:
		if !validName(value.Name) {
			return fmt.Errorf("invalid account name")
		}
		for _, group := range value.Groups {
			if !accountName.MatchString(group) {
				return fmt.Errorf("invalid group name")
			}
		}
	case contract.PasswordRequest:
		if !validName(value.Name) || !validPassword(value.Password) {
			return fmt.Errorf("invalid password input")
		}
	}
	return nil
}

// verifyLive sends a bounded token-validation intent to the outbound worker.
func (m *manager) verifyLive(ctx context.Context, token string) (authtoken.AccessClaims, error) {
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	stop := context.AfterFunc(m.ctx, cancel)
	defer stop()
	intent := authIntent{ctx: requestCtx, kind: "verify", token: token, result: make(chan authResult, 1)}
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

// revokeLogin ends a target account's sessions before privilege or identity changes.
func (m *manager) revokeLogin(ctx context.Context, name string) error {
	requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	stop := context.AfterFunc(m.ctx, cancel)
	defer stop()
	intent := authIntent{ctx: requestCtx, kind: "revoke", name: name, result: make(chan authResult, 1)}
	select {
	case m.authRequests <- intent:
	case <-requestCtx.Done():
		return requestCtx.Err()
	case <-m.ctx.Done():
		return m.ctx.Err()
	}
	select {
	case result := <-intent.result:
		return result.err
	case <-requestCtx.Done():
		return requestCtx.Err()
	case <-m.ctx.Done():
		return m.ctx.Err()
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
			switch intent.kind {
			case "verify":
				claims, err := authtoken.VerifyLive(intent.ctx, m.client, m.verifier, intent.token)
				intent.result <- authResult{claims: claims, err: err}
			case "revoke":
				var response authcontract.RevokeLoginSessionsResponse
				err := m.client.Request(intent.ctx, authcontract.RevokeLoginSessionsRPCSubject, authcontract.RevokeLoginSessionsRequest{Username: intent.name}, &response)
				if err == nil && !response.OK {
					err = fmt.Errorf("account session revocation was rejected")
				}
				intent.result <- authResult{err: err}
			default:
				intent.result <- authResult{err: fmt.Errorf("unsupported outbound account intent")}
			}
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

// handle checks one transport payload before enqueuing Users Manager work.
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
	case "remove":
		request, err := decode(ctx, m, envelope, func(r contract.RemoveRequest) string { return r.AccessToken })
		if err != nil {
			return nil, err
		}
		return m.submit(ctx, kind, request)
	case "groups":
		request, err := decode(ctx, m, envelope, func(r contract.GroupsRequest) string { return r.AccessToken })
		if err != nil {
			return nil, err
		}
		return m.submit(ctx, kind, request)
	case "password":
		request, err := decode(ctx, m, envelope, func(r contract.PasswordRequest) string { return r.AccessToken })
		if err != nil {
			return nil, err
		}
		return m.submit(ctx, kind, request)
	default:
		return nil, fmt.Errorf("unsupported Users Manager action")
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
				outcome := m.execute(work)
				if m.log != nil {
					if outcome.err != nil {
						m.log.Error("Users Manager operation failed", "action", work.kind, "error", outcome.err)
					} else if work.kind != "list" {
						m.log.Info("Users Manager operation completed", "action", work.kind)
					}
				}
				work.result <- outcome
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

// execute dispatches one previously validated Users Manager request.
func (m *manager) execute(work job) result {
	if err := work.ctx.Err(); err != nil {
		return result{err: err}
	}
	switch request := work.value.(type) {
	case contract.ListRequest:
		inventory, err := m.accounts.inventory()
		return result{value: inventory, err: err}
	case contract.CreateRequest:
		err := m.accounts.create(work.ctx, request)
		return result{value: contract.ActionResponse{Completed: err == nil}, err: err}
	case contract.RemoveRequest:
		if _, err := m.accounts.regularTarget(request.Name); err != nil {
			return result{err: err}
		}
		if err := m.revokeLogin(work.ctx, request.Name); err != nil {
			return result{err: err}
		}
		err := m.accounts.remove(work.ctx, request.Name)
		return result{value: contract.ActionResponse{Completed: err == nil}, err: err}
	case contract.GroupsRequest:
		if _, err := m.accounts.regularTarget(request.Name); err != nil {
			return result{err: err}
		}
		if err := m.revokeLogin(work.ctx, request.Name); err != nil {
			return result{err: err}
		}
		err := m.accounts.replaceGroups(work.ctx, request.Name, request.Groups)
		return result{value: contract.ActionResponse{Completed: err == nil}, err: err}
	case contract.PasswordRequest:
		if _, err := m.accounts.regularTarget(request.Name); err != nil {
			return result{err: err}
		}
		if err := m.revokeLogin(work.ctx, request.Name); err != nil {
			return result{err: err}
		}
		err := m.accounts.setPassword(request.Name, request.Password)
		return result{value: contract.ActionResponse{Completed: err == nil}, err: err}
	default:
		return result{err: fmt.Errorf("invalid Users Manager request")}
	}
}
