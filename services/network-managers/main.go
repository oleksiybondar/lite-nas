package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lite-nas/shared/authtoken"
	"lite-nas/shared/config"
	contract "lite-nas/shared/contracts/networkmanager"
	"lite-nas/shared/fileio"
	"lite-nas/shared/messaging"
	"lite-nas/shared/modules"
	"lite-nas/shared/roleauth"
)

const (
	maxRequest     = 16 * 1024
	maxOutput      = 96 * 1024
	commandTimeout = 12 * time.Second
)

// main runs one RPC service or one socket-activated host operation.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run selects the service and its fixed privilege boundary from process arguments.
func run() error {
	if len(os.Args) != 3 {
		return errors.New("expected rpc|host and network-manager|firewall-manager")
	}
	mode, service := os.Args[1], os.Args[2]
	if service != contract.NetworkService && service != contract.FirewallService {
		return errors.New("unknown network management service")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	switch mode {
	case "rpc":
		return serveRPC(ctx, service)
	case "host":
		return serveHost(ctx, service, os.Stdin, os.Stdout)
	default:
		return errors.New("unknown network management mode")
	}
}

// decode accepts exactly one bounded object with only declared fields.
func decode(reader io.Reader, limit int64, destination any) error {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return err
	}
	if int64(len(data)) > limit {
		return errors.New("message too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected trailing JSON")
	}
	return nil
}

// serveRPC authorizes sudo operators before forwarding an operation to the
// local executor. NATS dispatches callbacks for this subscription serially.
func serveRPC(ctx context.Context, service string) error {
	reader, err := fileio.NewFileReader("/etc/lite-nas/" + service + ".conf")
	if err != nil {
		return err
	}
	ini, err := config.LoadINI(reader)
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
	verifier, err := authtoken.NewVerifier(authtoken.VerifierOptions{
		Issuer: cfg.AuthTokens.Issuer, Audience: cfg.AuthTokens.Audience, ClockSkew: cfg.AuthTokens.ClockSkew,
	}, key)
	if err != nil {
		return err
	}
	infra, err := modules.NewCoreClientServerInfra(service, cfg.Logging, cfg.Messaging)
	if err != nil {
		return err
	}
	defer infra.Close()
	subject := contract.RoutesSubject
	if service == contract.FirewallService {
		subject = contract.FirewallSubject
	}
	err = infra.Server.RegisterRPC(subject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		requestCtx, cancel := context.WithTimeout(ctx, commandTimeout+3*time.Second)
		defer cancel()
		var request contract.Request
		if err := decode(bytes.NewReader(envelope.Payload), maxRequest, &request); err != nil {
			return nil, errors.New("invalid request")
		}
		if len(request.AccessToken) == 0 || len(request.AccessToken) > 8192 {
			infra.Logger.Warn("security_audit event=authorization_denied")
			return nil, errors.New("sudo group required")
		}
		claims, err := authtoken.VerifyLive(requestCtx, infra.Client, verifier, request.AccessToken)
		if err != nil || !roleauth.HasAnyRole(claims.Roles, []string{"sudo"}) {
			infra.Logger.Warn("security_audit event=authorization_denied")
			return nil, errors.New("sudo group required")
		}
		if _, err := commands(service, request.Operation); err != nil {
			return nil, err
		}
		result, err := callHost(requestCtx, service, request.Operation)
		if err != nil {
			infra.Logger.Error("host operation failed", "operation", request.Kind)
		}
		return result, err
	})
	if err != nil {
		return err
	}
	<-ctx.Done()
	return nil
}
