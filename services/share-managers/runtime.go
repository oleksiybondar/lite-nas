// Package sharemanagers runs the authenticated worker pipeline for both share managers.
package sharemanagers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-playground/validator/v10"

	"lite-nas/shared/authtoken"
	"lite-nas/shared/config"
	"lite-nas/shared/fileio"
	"lite-nas/shared/logger"
	"lite-nas/shared/messaging"
	"lite-nas/shared/modules"
	"lite-nas/shared/roleauth"
	"lite-nas/shared/workers"
)

// pipeline owns two bounded queues. RPC callbacks send live authorization
// checks to the outbound worker and authorized operations to the serial state
// worker. Workers stop on cancellation, and callbacks never close the queues.
type pipeline struct {
	ctx            context.Context
	server         messaging.Server
	log            logger.Logger
	validate       *validator.Validate
	verify         func(context.Context, string) (authtoken.AccessClaims, error)
	authorize      chan task
	operations     chan task
	protectedPaths []string
}

// task is one synchronous operation with a buffered outcome for cancellation.
type task struct {
	ctx  context.Context
	run  func(context.Context) (any, error)
	done chan outcome
}

// outcome returns one operation's response or error.
type outcome struct {
	value any
	err   error
}

// managerMain starts one manager process and forwards termination into both workers.
func managerMain(identity string, register func(*pipeline, []string) error) {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	if err := run(ctx, identity, register); err != nil {
		_, _ = os.Stderr.WriteString(identity + ": " + err.Error() + "\n")
		os.Exit(1)
	}
}

// run binds the restricted transport identity and starts both manager workers.
func run(ctx context.Context, identity string, register func(*pipeline, []string) error) error {
	if os.Geteuid() == 0 {
		return errors.New("share managers require a dedicated non-root user")
	}
	reader, err := fileio.NewFileReader("/etc/lite-nas/" + identity + ".conf")
	if err != nil {
		return err
	}
	ini, err := config.LoadINI(reader)
	if err != nil {
		return err
	}
	roots, err := shareRoots(ini.Section("sharing").Key("roots").Strings(","))
	if err != nil {
		return err
	}
	protected, err := protectedSharePaths(ini.Section("sharing").Key("protected_paths").Strings(","))
	if err != nil {
		return err
	}
	cfg, err := config.LoadSharedAuthTokenConfig(ini)
	if err != nil {
		return err
	}
	cert, err := os.ReadFile(cfg.AuthTokens.VerificationCert)
	if err != nil {
		return err
	}
	key, err := authtoken.ParseEd25519CertificatePublicKeyPEM(cert)
	if err != nil {
		return err
	}
	verifier, err := authtoken.NewVerifier(authtoken.VerifierOptions{Issuer: cfg.AuthTokens.Issuer, Audience: cfg.AuthTokens.Audience, ClockSkew: cfg.AuthTokens.ClockSkew}, key)
	if err != nil {
		return err
	}
	infra, err := modules.NewCoreClientServerInfra(identity, cfg.Logging, cfg.Messaging)
	if err != nil {
		return err
	}
	defer infra.Close()
	p := &pipeline{ctx: ctx, server: infra.Server, log: infra.Logger, validate: validator.New(validator.WithRequiredStructEnabled()), authorize: make(chan task, 16), operations: make(chan task, 16)}
	p.protectedPaths = protected
	p.verify = func(ctx context.Context, token string) (authtoken.AccessClaims, error) {
		return authtoken.VerifyLive(ctx, infra.Client, verifier, token)
	}
	if err := register(p, roots); err != nil {
		return err
	}
	authDone := startWorker(ctx, p.authorize)
	managerDone := startWorker(ctx, p.operations)
	<-ctx.Done()
	if err := infra.Server.Drain(); err != nil {
		p.log.Error("sharing RPC drain failed")
	}
	<-authDone
	<-managerDone
	return nil
}

// startWorker runs one owned operation at a time until service cancellation.
func startWorker(ctx context.Context, tasks <-chan task) <-chan struct{} {
	done := make(chan struct{})
	workers.NewBaseWorker(func(ctx context.Context) {
		defer close(done)
		for ctx.Err() == nil {
			select {
			case <-ctx.Done():
				return
			case job := <-tasks:
				if err := ctx.Err(); err != nil {
					job.done <- outcome{err: err}
					return
				}
				if err := job.ctx.Err(); err != nil {
					job.done <- outcome{err: err}
					continue
				}
				value, err := job.run(job.ctx)
				job.done <- outcome{value: value, err: err}
			}
		}
	}).Start(ctx)
	return done
}

// submit waits for a bounded worker, the caller, or service cancellation.
func submit(ctx context.Context, queue chan<- task, run func(context.Context) (any, error)) (any, error) {
	job := task{ctx: ctx, run: run, done: make(chan outcome, 1)}
	select {
	case queue <- job:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case result := <-job.done:
		return result.value, result.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// sharingAdministrator checks the live token's LiteNAS administrator role.
func sharingAdministrator(claims authtoken.AccessClaims) bool {
	return roleauth.MatchesRequirement(claims.Roles, roleauth.RequirementAdministrator)
}

// registerRPC uses the default administrator requirement for a management operation.
func registerRPC[T any](p *pipeline, subject string, token func(T) string, action func(context.Context, T) (any, error)) error {
	return registerScopedRPC(p, subject, token, func(claims authtoken.AccessClaims, _ T) bool {
		return sharingAdministrator(claims)
	}, func(ctx context.Context, request T, _ authtoken.AccessClaims) (any, error) {
		return action(ctx, request)
	})
}

// registerScopedRPC validates a live principal before passing it to a serialized operation.
func registerScopedRPC[T any](p *pipeline, subject string, token func(T) string, allow func(authtoken.AccessClaims, T) bool, action func(context.Context, T, authtoken.AccessClaims) (any, error)) error {
	return p.server.RegisterRPC(subject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		stop := context.AfterFunc(p.ctx, cancel)
		defer stop()
		var request T
		if len(envelope.Payload) > 24*1024 {
			return nil, errors.New("request too large")
		}
		decoder := json.NewDecoder(bytes.NewReader(envelope.Payload))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || p.validate.Struct(request) != nil {
			return nil, errors.New("invalid sharing request")
		}
		verified, err := submit(ctx, p.authorize, func(ctx context.Context) (any, error) {
			claims, err := p.verify(ctx, token(request))
			if err != nil || !allow(claims, request) {
				return nil, errors.New("sharing operation forbidden")
			}
			return claims, nil
		})
		if err != nil {
			p.log.Warn("security_audit event=authorization_denied", "subject", subject)
			return nil, err
		}
		claims := verified.(authtoken.AccessClaims)
		value, err := submit(ctx, p.operations, func(ctx context.Context) (any, error) { return action(ctx, request, claims) })
		if err != nil {
			p.log.Error("sharing operation failed", "subject", subject, "error", err)
		}
		return value, err
	})
}
