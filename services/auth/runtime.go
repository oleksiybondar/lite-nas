package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"os"
	"strings"
	"time"

	"lite-nas/services/auth/modules"
	"lite-nas/services/auth/sessions"
	"lite-nas/shared/authtoken"
	sharedconfig "lite-nas/shared/config"
	sharedcontracts "lite-nas/shared/contracts"
	authcontract "lite-nas/shared/contracts/auth"
	rbaccontract "lite-nas/shared/contracts/rbac"
	securitycontract "lite-nas/shared/contracts/securityloggingmanager"
	"lite-nas/shared/logger"
	"lite-nas/shared/messaging"
	"lite-nas/shared/pamauth"
	"lite-nas/shared/roleauth"
)

const (
	packagedConfigPath = "/etc/lite-nas/auth.conf"
	serviceName        = sharedcontracts.ServiceAuth
	pamServiceName     = "litenas-auth"
	refreshTokenTTL    = 24 * time.Hour
	serviceTokenTTL    = 36 * time.Hour
	rbacLookupTimeout  = 300 * time.Millisecond
	sessionIDBytes     = 16
)

// run assembles the auth-service runtime and keeps the process alive until
// shutdown while the service contract surface is still being built out.
//
// Parameters:
//   - ctx: process-lifetime context cancelled by OS signal handling
func run(ctx context.Context) error {
	infra, err := modules.NewInfraModule(packagedConfigPath, serviceName)
	if err != nil {
		return err
	}
	defer infra.Close()

	tokenRuntime, err := newAuthTokenRuntime(infra.Config.AuthTokens)
	if err != nil {
		return err
	}

	authModule, err := modules.NewAuthModule(pamServiceName)
	if err != nil {
		return err
	}
	lockdown, err := openLockdownStore(lockdownStatePath)
	if err != nil {
		return err
	}

	enrollmentVerifier, err := pamauth.NewAuthenticator("litenas-mfa-enroll")
	if err != nil {
		return err
	}
	settingsVerifier, err := pamauth.NewAuthenticator("litenas-mfa-settings")
	if err != nil {
		return err
	}

	runtimeDeps := authRuntime{
		MFA:               &mfaEnrollment{verify: enrollmentVerifier, reauthenticate: settingsVerifier},
		Auth:              authModule,
		Tokens:            tokenRuntime,
		RefreshStore:      newRefreshStore(infra.Config.AuthTokens),
		ServiceTokenStore: newServiceTokenStore(time.Now),
		CaptionGrants:     nil,
		Validator:         newRequestValidator(),
		Client:            infra.Client,
		Lockdown:          lockdown,
		Conversations:     newPasswordConversations(ctx, pamServiceName, infra.Logger),
		Log:               infra.Logger,
	}
	if err := lockdown.replayPending(ctx, infra.Client); err != nil {
		return err
	}
	grants, err := openCaptionGrantStore(captionGrantStatePath, time.Now)
	if err != nil {
		return err
	}
	runtimeDeps.CaptionGrants = grants
	if err := registerRPCHandlers(infra.Server, runtimeDeps); err != nil {
		return err
	}

	infra.Logger.Info(
		"auth service started",
		"config", packagedConfigPath,
		"pam_service", runtimeDeps.Auth.ServiceName,
		"token_runtime_ready", true,
		"refresh_sessions", runtimeDeps.RefreshStore.Len(),
	)

	<-ctx.Done()

	infra.Logger.Info("auth service stopping")
	return ctx.Err()
}

type authRuntime struct {
	MFA               *mfaEnrollment
	Auth              modules.Auth
	Tokens            authTokenRuntime
	RefreshStore      *sessions.Store
	ServiceTokenStore *serviceTokenStore
	CaptionGrants     *captionGrantStore
	Validator         requestValidator
	Client            messaging.Client
	Lockdown          *lockdownStore
	Conversations     *passwordConversations
	Log               logger.Logger
}

type authTokenRuntime struct {
	Issuer        authtoken.Issuer
	ServiceIssuer authtoken.Issuer
	Verifier      authtoken.Verifier
}

func newAuthTokenRuntime(cfg sharedconfig.AuthTokenConfig) (authTokenRuntime, error) {
	issuer, err := newAuthTokenIssuer(cfg)
	if err != nil {
		return authTokenRuntime{}, err
	}
	serviceIssuer, err := newServiceAuthTokenIssuer(cfg)
	if err != nil {
		return authTokenRuntime{}, err
	}

	verifier, err := newAuthTokenVerifier(cfg)
	if err != nil {
		return authTokenRuntime{}, err
	}

	return authTokenRuntime{
		Issuer:        issuer,
		ServiceIssuer: serviceIssuer,
		Verifier:      verifier,
	}, nil
}

func newAuthTokenIssuer(cfg sharedconfig.AuthTokenConfig) (authtoken.Issuer, error) {
	signingKeyData, err := os.ReadFile(cfg.SigningKey) // #nosec G304 -- path comes from service config
	if err != nil {
		return authtoken.Issuer{}, err
	}

	signingKey, err := authtoken.ParseEd25519PrivateKeyPEM(signingKeyData)
	if err != nil {
		return authtoken.Issuer{}, err
	}

	return authtoken.NewIssuer(issuerOptions(cfg), signingKey)
}

// newServiceAuthTokenIssuer builds the dedicated S2S token issuer.
func newServiceAuthTokenIssuer(cfg sharedconfig.AuthTokenConfig) (authtoken.Issuer, error) {
	signingKeyData, err := os.ReadFile(cfg.SigningKey) // #nosec G304 -- path comes from service config
	if err != nil {
		return authtoken.Issuer{}, err
	}

	signingKey, err := authtoken.ParseEd25519PrivateKeyPEM(signingKeyData)
	if err != nil {
		return authtoken.Issuer{}, err
	}

	return authtoken.NewIssuer(serviceIssuerOptions(cfg), signingKey)
}

func newAuthTokenVerifier(cfg sharedconfig.AuthTokenConfig) (authtoken.Verifier, error) {
	verificationCertData, err := os.ReadFile(cfg.VerificationCert) // #nosec G304 -- path comes from service config
	if err != nil {
		return authtoken.Verifier{}, err
	}

	verificationKey, err := authtoken.ParseEd25519CertificatePublicKeyPEM(verificationCertData)
	if err != nil {
		return authtoken.Verifier{}, err
	}

	return authtoken.NewVerifier(verifierOptions(cfg), verificationKey)
}

func issuerOptions(cfg sharedconfig.AuthTokenConfig) authtoken.IssuerOptions {
	return authtoken.IssuerOptions{
		Issuer:         cfg.Issuer,
		Audience:       cfg.Audience,
		AccessLifetime: cfg.AccessLifetime,
	}
}

// serviceIssuerOptions resolves issuer options for S2S token minting.
func serviceIssuerOptions(cfg sharedconfig.AuthTokenConfig) authtoken.IssuerOptions {
	return authtoken.IssuerOptions{
		Issuer:         cfg.Issuer,
		Audience:       cfg.Audience,
		AccessLifetime: serviceTokenTTL,
	}
}

func verifierOptions(cfg sharedconfig.AuthTokenConfig) authtoken.VerifierOptions {
	return authtoken.VerifierOptions{
		Issuer:    cfg.Issuer,
		Audience:  cfg.Audience,
		ClockSkew: cfg.ClockSkew,
	}
}

func newRefreshStore(cfg sharedconfig.AuthTokenConfig) *sessions.Store {
	return sessions.NewStore(
		time.Now,
		sessions.StoreOptions{EnforceClientIP: cfg.EnforceRefreshClientIP, RevocationTTL: cfg.AccessLifetime + cfg.ClockSkew},
	)
}

func registerRPCHandlers(server messaging.Server, runtimeDeps authRuntime) error {
	if err := registerUserRPCHandlers(server, runtimeDeps); err != nil {
		return err
	}
	if err := registerServiceRPCHandlers(server, runtimeDeps); err != nil {
		return err
	}

	return nil
}

func registerUserRPCHandlers(server messaging.Server, runtimeDeps authRuntime) error {
	if err := registerMFARPC(server, runtimeDeps); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.LoginRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		return handleLoginRPCWithContext(ctx, runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.PasswordChangeStartRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		return handlePasswordChangeStartRPC(ctx, runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.PasswordChangeReplyRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		return handlePasswordChangeReplyRPC(ctx, runtimeDeps, envelope)
	}); err != nil {
		return err
	}

	if err := server.RegisterRPC(authcontract.RefreshRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleRefreshRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}

	if err := server.RegisterRPC(authcontract.LogoutRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleLogoutRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}

	if err := server.RegisterRPC(authcontract.ValidateAccessTokenRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleValidateAccessTokenRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.RevokeSessionRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleRevokeSessionRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.RevokeLoginSessionsRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleRevokeLoginSessionsRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.ListSessionsRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleListSessionsRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}

	return nil
}

func registerServiceRPCHandlers(server messaging.Server, runtimeDeps authRuntime) error {
	if err := server.RegisterRPC(authcontract.RevokeMatchedSessionsRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleRevokeMatchedSessionsRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.CaptionGrantIssueRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleCaptionGrantIssueRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.CaptionGrantValidateRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleCaptionGrantValidateRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.CaptionGrantRevokeRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleCaptionGrantRevokeRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.ServiceTokenLoginRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleServiceTokenLoginRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.IntegrityServiceLoginRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleServiceTokenLoginRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.ServiceTokenRefreshRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleServiceTokenRefreshRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.IntegrityServiceRefreshRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleServiceTokenRefreshRPC(runtimeDeps, envelope)
	}); err != nil {
		return err
	}
	if err := server.RegisterRPC(authcontract.SetLockdownRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		return handleSetLockdownRPC(ctx, runtimeDeps, envelope)
	}); err != nil {
		return err
	}

	return nil
}

// handleRevokeMatchedSessionsRPC accepts only exact, bounded account and IP
// evidence from the NATS identity allowed to publish this service subject.
func handleRevokeMatchedSessionsRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.RevokeMatchedSessionsResponse, error) {
	var request authcontract.RevokeMatchedSessionsRequest
	if len(envelope.Payload) == 0 || len(envelope.Payload) > 1024 {
		return authcontract.RevokeMatchedSessionsResponse{}, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(envelope.Payload))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || decoder.Decode(new(any)) != io.EOF || !validateRPCRequest(runtimeDeps.Validator, request) || strings.TrimSpace(request.Login) != request.Login || strings.ContainsAny(request.Login, " \t\r\n\x00") {
		return authcontract.RevokeMatchedSessionsResponse{}, nil
	}
	address, err := netip.ParseAddr(request.ClientIP)
	if err != nil || !address.IsGlobalUnicast() || address.Zone() != "" || address.Unmap().String() != request.ClientIP {
		return authcontract.RevokeMatchedSessionsResponse{}, nil
	}
	return authcontract.RevokeMatchedSessionsResponse{Revoked: runtimeDeps.RefreshStore.RevokeMatchedBrowserSessions(request.Login, request.ClientIP)}, nil
}

func handleLoginRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.LoginResponse, error) {
	return handleLoginRPCWithContext(context.Background(), runtimeDeps, envelope)
}

func handleLoginRPCWithContext(ctx context.Context, runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.LoginResponse, error) {
	var request authcontract.LoginRequest
	if !decodeRPCRequest(envelope, &request, runtimeDeps.Validator) {
		return authcontract.LoginResponse{Status: authcontract.StatusDenied}, nil
	}
	if runtimeDeps.Conversations != nil {
		if lockdownActive(runtimeDeps) {
			return authcontract.LoginResponse{Status: authcontract.StatusDenied}, nil
		}
		event, flow, ok := runtimeDeps.Conversations.start(ctx, request, false)
		if !ok {
			return authcontract.LoginResponse{Status: authcontract.StatusDenied}, nil
		}
		return loginResponseForConversation(runtimeDeps, event, flow), nil
	}
	if runtimeDeps.Lockdown != nil {
		// Hold the read lock through session issuance so a completed lockdown
		// RPC cannot race a newly admitted user login.
		runtimeDeps.Lockdown.mu.RLock()
		defer runtimeDeps.Lockdown.mu.RUnlock()
		if runtimeDeps.Lockdown.state.Lockdown {
			return authcontract.LoginResponse{Status: authcontract.StatusDenied}, nil
		}
	}

	result, authenticated := authenticatePrincipal(runtimeDeps, request)
	if !authenticated {
		return loginResponseFromPAM(result), nil
	}
	// Serialize token issuance with policy changes. Authentication can take
	// time, so acquire the read lock only after PAM has returned.
	if runtimeDeps.Lockdown != nil {
		runtimeDeps.Lockdown.mu.RLock()
		defer runtimeDeps.Lockdown.mu.RUnlock()
		if runtimeDeps.Lockdown.state.Lockdown {
			return authcontract.LoginResponse{Status: authcontract.StatusDenied}, nil
		}
	}

	return issueLoginSession(runtimeDeps, request, result), nil
}

// issueLoginSession mints the token pair after PAM returns an authenticated result.
func issueLoginSession(runtimeDeps authRuntime, request authcontract.LoginRequest, result pamauth.Result) authcontract.LoginResponse {
	login := result.Username
	if login == "" {
		if runtimeDeps.Log != nil {
			runtimeDeps.Log.Warn("PAM reported successful authentication without a username")
		}
		return authcontract.LoginResponse{Status: authcontract.StatusServiceUnavailable}
	}
	principal, err := resolveBrowserPrincipalRoles(runtimeDeps, login)
	if err != nil {
		return authcontract.LoginResponse{Status: authcontract.StatusServiceUnavailable}
	}
	refreshToken, record, created := createRefreshToken(runtimeDeps, request, principal.UID, login)
	if !created {
		return authcontract.LoginResponse{Status: authcontract.StatusDenied}
	}
	accessToken, issued := issueAccessToken(runtimeDeps, principal.UID, login, principal.Groups, record.SessionID, request.Source)
	if !issued {
		_ = runtimeDeps.RefreshStore.Revoke(refreshToken)
		return authcontract.LoginResponse{Status: authcontract.StatusDenied}
	}

	response := loginResponseFromPAM(result)
	response.AccessToken = accessToken
	response.RefreshToken = refreshToken
	return response
}

func authenticatePrincipal(runtimeDeps authRuntime, request authcontract.LoginRequest) (pamauth.Result, bool) {
	result, err := runtimeDeps.Auth.Authenticator.Authenticate(pamauth.AuthenticateRequest{
		Username: request.Username,
		Password: request.Password,
		ClientIP: request.ClientIP,
	})
	if err != nil {
		return result, false
	}
	if result.Code != pamauth.OutcomeAuthenticated {
		return result, false
	}

	return result, true
}

func issueAccessToken(runtimeDeps authRuntime, subject string, login string, roles []string, sessionID string, application ...string) (string, bool) {
	app := ""
	if len(application) > 0 {
		app = application[0]
	}
	accessToken, _, err := runtimeDeps.Tokens.Issuer.Issue(authtoken.Principal{
		SessionID:   sessionID,
		Subject:     subject,
		Login:       login,
		Roles:       roles,
		Application: app,
	})
	if err != nil {
		return "", false
	}

	return accessToken, true
}

// resolvePrincipalRoles retains the fallback for internal service identities.
func resolvePrincipalRoles(runtimeDeps authRuntime, username string) (string, []string) {
	response, err := requestPrincipalRoles(runtimeDeps, username)
	if err != nil {
		return username, nil
	}
	if response.UID == "" {
		return username, response.Groups
	}
	return response.UID, response.Groups
}

// resolveBrowserPrincipalRoles retries once before reporting a dependency failure.
func resolveBrowserPrincipalRoles(runtimeDeps authRuntime, username string) (rbaccontract.GetSubjectRolesResponse, error) {
	var err error
	for attempt := 1; attempt <= 2; attempt++ {
		var response rbaccontract.GetSubjectRolesResponse
		response, err = requestPrincipalRoles(runtimeDeps, username)
		if err == nil {
			if response.UID != "" {
				return response, nil
			}
			err = errors.New("RBAC returned no identity")
		}
		if runtimeDeps.Log != nil {
			runtimeDeps.Log.Warn("browser session role lookup failed", "attempt", attempt, "error", err)
		}
	}
	return rbaccontract.GetSubjectRolesResponse{}, errors.New("browser session role lookup unavailable")
}

func requestPrincipalRoles(runtimeDeps authRuntime, username string) (rbaccontract.GetSubjectRolesResponse, error) {
	if runtimeDeps.Client == nil {
		return rbaccontract.GetSubjectRolesResponse{}, errors.New("RBAC client unavailable")
	}

	ctx, cancel := context.WithTimeout(context.Background(), rbacLookupTimeout)
	defer cancel()

	var response rbaccontract.GetSubjectRolesResponse
	err := runtimeDeps.Client.Request(
		ctx,
		rbaccontract.GetSubjectRolesRPCSubject,
		rbaccontract.GetSubjectRolesRequest{Username: username},
		&response,
	)
	return response, err
}

func createRefreshToken(runtimeDeps authRuntime, request authcontract.LoginRequest, subject string, username string) (string, sessions.RefreshRecord, bool) {
	refreshToken, record, err := runtimeDeps.RefreshStore.Create(sessions.CreateInput{
		SessionID: newSessionID(),
		Subject:   subject,
		Login:     username,
		Source:    request.Source,
		Context:   refreshContext(request.ClientIP, request.UserAgent),
		TTL:       refreshTokenTTL,
	})
	if err != nil {
		return "", sessions.RefreshRecord{}, false
	}

	return refreshToken.Value, record, true
}

func handleRefreshRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.RefreshResponse, error) {
	var request authcontract.RefreshRequest
	if !decodeRPCRequest(envelope, &request, runtimeDeps.Validator) {
		return authcontract.RefreshResponse{}, nil
	}
	if runtimeDeps.Lockdown != nil {
		runtimeDeps.Lockdown.mu.RLock()
		defer runtimeDeps.Lockdown.mu.RUnlock()
		if runtimeDeps.Lockdown.state.Lockdown {
			return authcontract.RefreshResponse{}, nil
		}
	}

	requestContext := refreshContext(request.ClientIP, request.UserAgent)
	record, err := runtimeDeps.RefreshStore.Lookup(request.RefreshToken, requestContext)
	if err != nil {
		return authcontract.RefreshResponse{}, nil
	}

	principal, err := resolveBrowserPrincipalRoles(runtimeDeps, record.Login)
	if err != nil {
		return authcontract.RefreshResponse{}, err
	}
	accessToken, issued := issueAccessToken(runtimeDeps, principal.UID, record.Login, principal.Groups, record.SessionID, record.Source)
	if !issued {
		return authcontract.RefreshResponse{}, nil
	}

	// Revalidate when rotating so concurrent refreshes and revocations win
	// before this access token can be returned.
	refreshToken, _, err := runtimeDeps.RefreshStore.Rotate(request.RefreshToken, requestContext)
	if err != nil {
		return authcontract.RefreshResponse{}, nil
	}

	return authcontract.RefreshResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken.Value,
	}, nil
}

func handleLogoutRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.LogoutResponse, error) {
	var request authcontract.LogoutRequest
	if !decodeRPCRequest(envelope, &request, runtimeDeps.Validator) {
		return authcontract.LogoutResponse{}, nil
	}

	if !revokeRefreshToken(runtimeDeps, request.RefreshToken) {
		return authcontract.LogoutResponse{}, nil
	}

	return authcontract.LogoutResponse{LoggedOut: true}, nil
}

func revokeRefreshToken(runtimeDeps authRuntime, refreshToken string) bool {
	return runtimeDeps.RefreshStore.Revoke(refreshToken) == nil
}

func handleValidateAccessTokenRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.ValidateAccessTokenResponse, error) {
	var request authcontract.ValidateAccessTokenRequest
	if !decodeRPCRequest(envelope, &request, runtimeDeps.Validator) {
		return authcontract.ValidateAccessTokenResponse{Valid: false, Status: authcontract.StatusDenied}, nil
	}

	claims, verified := verifyAccessToken(runtimeDeps, request.AccessToken)
	if !verified {
		return authcontract.ValidateAccessTokenResponse{Valid: false, Status: authcontract.StatusDenied}, nil
	}

	return authcontract.ValidateAccessTokenResponse{
		Valid:       true,
		Status:      authcontract.StatusAuthenticated,
		Username:    claims.Login,
		Application: claims.Application,
	}, nil
}

func verifyAccessToken(runtimeDeps authRuntime, accessToken string) (authtoken.AccessClaims, bool) {
	claims, err := runtimeDeps.Tokens.Verifier.Verify(accessToken)
	if err != nil || runtimeDeps.RefreshStore.IsRevoked(claims.SessionID) {
		return authtoken.AccessClaims{}, false
	}

	return claims, true
}

// handleRevokeSessionRPC revokes one login session after administrator authorization.
func handleRevokeSessionRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.RevokeSessionResponse, error) {
	var request authcontract.RevokeSessionRequest
	if !decodeRPCRequest(envelope, &request, runtimeDeps.Validator) {
		return authcontract.RevokeSessionResponse{}, nil
	}
	claims, valid := verifyAccessToken(runtimeDeps, request.AccessToken)
	if !valid || !roleauth.MatchesRequirement(claims.Roles, roleauth.RequirementAdministrator) {
		return authcontract.RevokeSessionResponse{}, nil
	}
	return authcontract.RevokeSessionResponse{Revoked: runtimeDeps.RefreshStore.RevokeSession(request.SessionID)}, nil
}

// handleRevokeLoginSessionsRPC accepts a NATS-identity-restricted invalidation
// before Users Manager changes or removes the host account.
func handleRevokeLoginSessionsRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.RevokeLoginSessionsResponse, error) {
	var request authcontract.RevokeLoginSessionsRequest
	if !decodeRPCRequest(envelope, &request, runtimeDeps.Validator) || runtimeDeps.RefreshStore == nil {
		if runtimeDeps.Log != nil {
			runtimeDeps.Log.Warn("security_audit event=account_session_revocation_rejected")
		}
		return authcontract.RevokeLoginSessionsResponse{}, nil
	}
	return authcontract.RevokeLoginSessionsResponse{OK: true, Revoked: runtimeDeps.RefreshStore.RevokeLoginSessions(request.Username)}, nil
}

// handleListSessionsRPC returns active login sessions to an administrator.
func handleListSessionsRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.ListSessionsResponse, error) {
	var request authcontract.ListSessionsRequest
	if !decodeRPCRequest(envelope, &request, runtimeDeps.Validator) {
		return authcontract.ListSessionsResponse{}, nil
	}
	claims, valid := verifyAccessToken(runtimeDeps, request.AccessToken)
	if !valid || !roleauth.MatchesRequirement(claims.Roles, roleauth.RequirementAdministrator) {
		return authcontract.ListSessionsResponse{}, nil
	}
	response := authcontract.ListSessionsResponse{Sessions: []authcontract.SessionSummary{}}
	for _, session := range runtimeDeps.RefreshStore.List() {
		response.Sessions = append(response.Sessions, authcontract.SessionSummary{SessionID: session.SessionID, Subject: session.Subject, Login: session.Login, Source: session.Source, ExpiresAt: session.ExpiresAt})
	}
	return response, nil
}

// handleServiceTokenLoginRPC mints a new service token pair for one service.
func handleServiceTokenLoginRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.ServiceTokenLoginResponse, error) {
	var request authcontract.ServiceTokenLoginRequest
	if !decodeRPCRequest(envelope, &request, runtimeDeps.Validator) ||
		(request.Service == authcontract.IntegrityServiceLogin) != (envelope.Subject == authcontract.IntegrityServiceLoginRPCSubject) {
		return authcontract.ServiceTokenLoginResponse{}, nil
	}

	accessToken, refreshToken, expiresAt, issued := issueServiceToken(runtimeDeps, request.Service)
	if !issued {
		return authcontract.ServiceTokenLoginResponse{}, nil
	}

	return authcontract.ServiceTokenLoginResponse{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// handleServiceTokenRefreshRPC rotates a service token pair from refresh token.
func handleServiceTokenRefreshRPC(runtimeDeps authRuntime, envelope messaging.Envelope) (authcontract.ServiceTokenRefreshResponse, error) {
	var request authcontract.ServiceTokenRefreshRequest
	if !decodeRPCRequest(envelope, &request, runtimeDeps.Validator) ||
		(request.Service == authcontract.IntegrityServiceLogin) != (envelope.Subject == authcontract.IntegrityServiceRefreshRPCSubject) {
		return authcontract.ServiceTokenRefreshResponse{}, nil
	}

	accessToken, newRefreshToken, expiresAt, rotated := rotateServiceToken(runtimeDeps, request.Service, request.RefreshToken)
	if !rotated {
		return authcontract.ServiceTokenRefreshResponse{}, nil
	}

	return authcontract.ServiceTokenRefreshResponse{
		AccessToken:  accessToken,
		RefreshToken: newRefreshToken,
		ExpiresAt:    expiresAt,
	}, nil
}

// serviceTokenPrincipal gives Integrity a bounded alert capability independent
// of host group lookup. The Integrity login and refresh subjects mint this identity.
func serviceTokenPrincipal(runtimeDeps authRuntime, service string) authtoken.Principal {
	if service == authcontract.IntegrityServiceLogin {
		return authtoken.Principal{
			Subject: service,
			Login:   service,
			Scopes:  []string{securitycontract.IntegrityAlertScope},
		}
	}
	subject, roles := resolvePrincipalRoles(runtimeDeps, service)
	return authtoken.Principal{Subject: subject, Login: service, Roles: roles}
}

// issueServiceToken creates and stores one active service token session.
func issueServiceToken(runtimeDeps authRuntime, service string) (string, string, time.Time, bool) {
	accessToken, claims, err := runtimeDeps.Tokens.ServiceIssuer.Issue(serviceTokenPrincipal(runtimeDeps, service))
	if err != nil {
		return "", "", time.Time{}, false
	}

	refreshToken := newSessionID()
	expiresAt := claims.ExpiresAt.Time
	runtimeDeps.ServiceTokenStore.Upsert(service, refreshToken, expiresAt)
	return accessToken, refreshToken, expiresAt, true
}

// rotateServiceToken rotates a service token session when refresh token matches.
func rotateServiceToken(runtimeDeps authRuntime, service string, refreshToken string) (string, string, time.Time, bool) {
	accessToken, claims, err := runtimeDeps.Tokens.ServiceIssuer.Issue(serviceTokenPrincipal(runtimeDeps, service))
	if err != nil {
		return "", "", time.Time{}, false
	}

	newRefreshToken := newSessionID()
	expiresAt := claims.ExpiresAt.Time
	if !runtimeDeps.ServiceTokenStore.Rotate(service, refreshToken, newRefreshToken, expiresAt) {
		return "", "", time.Time{}, false
	}

	return accessToken, newRefreshToken, expiresAt, true
}

func decodeRPCRequest(envelope messaging.Envelope, request any, validator requestValidator) bool {
	if err := json.Unmarshal(envelope.Payload, request); err != nil {
		return false
	}

	return validateRPCRequest(validator, request)
}

func loginResponseFromPAM(result pamauth.Result) authcontract.LoginResponse {
	return authcontract.LoginResponse{
		Status:            authStatusFromPAM(result.Code),
		Username:          result.Username,
		Messages:          authMessagesFromPAM(result.Messages),
		CanChangePassword: result.CanChangePassword,
	}
}

func authStatusFromPAM(outcome pamauth.OutcomeCode) authcontract.Status {
	switch outcome {
	case pamauth.OutcomeAuthenticated:
		return authcontract.StatusAuthenticated
	case pamauth.OutcomePasswordChangeNeeded:
		return authcontract.StatusPasswordChangeRequired
	case pamauth.OutcomeServiceUnavailable:
		return authcontract.StatusServiceUnavailable
	default:
		return authcontract.StatusDenied
	}
}

func authMessagesFromPAM(messages []pamauth.Message) []authcontract.Message {
	if len(messages) == 0 {
		return nil
	}

	converted := make([]authcontract.Message, 0, len(messages))
	for _, message := range messages {
		converted = append(converted, authcontract.Message{
			Level: authMessageLevelFromPAM(message.Level),
			Text:  message.Text,
		})
	}

	return converted
}

func authMessageLevelFromPAM(level pamauth.MessageLevel) authcontract.MessageLevel {
	switch level {
	case pamauth.MessageLevelInfo:
		return authcontract.MessageLevelInfo
	case pamauth.MessageLevelWarn:
		return authcontract.MessageLevelWarn
	default:
		return authcontract.MessageLevelError
	}
}

func refreshContext(clientIP string, userAgent string) sessions.RefreshContext {
	return sessions.RefreshContext{
		ClientIP:  clientIP,
		UserAgent: userAgent,
	}
}

func newSessionID() string {
	data := make([]byte, sessionIDBytes)
	if _, err := rand.Read(data); err != nil {
		return time.Now().UTC().Format(time.RFC3339Nano)
	}

	return base64.RawURLEncoding.EncodeToString(data)
}
