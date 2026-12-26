package main

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"lite-nas/services/auth/modules"
	"lite-nas/services/auth/sessions"
	"lite-nas/shared/authtoken"
	authcontract "lite-nas/shared/contracts/auth"
	rbaccontract "lite-nas/shared/contracts/rbac"
	"lite-nas/shared/messaging"
	"lite-nas/shared/pamauth"
	"lite-nas/shared/testutil/cryptotest"
)

type runtimeAuthenticatorStub struct {
	result pamauth.Result
	err    error
}

// TestRevokeMatchedSessionsRPCRejectsOptionShapedIP validates the service
// boundary before any active browser session is touched.
func TestRevokeMatchedSessionsRPCRejectsOptionShapedIP(t *testing.T) {
	runtimeDeps, _ := loginRPCFixture(t)
	response, err := handleRevokeMatchedSessionsRPC(runtimeDeps, rpcEnvelope(t, authcontract.RevokeMatchedSessionsRequest{Login: "alice", ClientIP: "--all"}))
	if err != nil || response.Revoked != 0 {
		t.Fatalf("malformed target accepted: %+v, %v", response, err)
	}
}

func (a runtimeAuthenticatorStub) Authenticate(pamauth.AuthenticateRequest) (pamauth.Result, error) {
	return a.result, a.err
}

type runtimeRecordingServer struct {
	handlers map[string]messaging.RPCHandler
	errs     map[string]error
}

func (s *runtimeRecordingServer) Subscribe(string, messaging.MessageHandler) error {
	return nil
}

func (s *runtimeRecordingServer) RegisterRPC(subject string, handler messaging.RPCHandler) error {
	if err := s.errs[subject]; err != nil {
		return err
	}
	if s.handlers == nil {
		s.handlers = make(map[string]messaging.RPCHandler)
	}
	s.handlers[subject] = handler
	return nil
}

func (s *runtimeRecordingServer) UseSubscriptionMiddleware(...messaging.SubscriptionMiddleware) {}

func (s *runtimeRecordingServer) UseRPCMiddleware(...messaging.RPCMiddleware) {}

func (s *runtimeRecordingServer) Drain() error { return nil }
func (s *runtimeRecordingServer) Close()       {}

type runtimeClientStub struct {
	expectedUsername string
	response         rbaccontract.GetSubjectRolesResponse
	err              error
}

func (c runtimeClientStub) Publish(context.Context, string, any) error { return nil }

func (c runtimeClientStub) Request(_ context.Context, subject string, request any, response any) error {
	if c.expectedUsername != "" {
		lookup, ok := request.(rbaccontract.GetSubjectRolesRequest)
		if !ok || subject != rbaccontract.GetSubjectRolesRPCSubject || lookup.Username != c.expectedUsername {
			return errors.New("RBAC lookup did not use the authenticated username")
		}
	}
	if c.err != nil {
		return c.err
	}
	if typed, ok := response.(*rbaccontract.GetSubjectRolesResponse); ok {
		*typed = c.response
	}
	return nil
}

func (c runtimeClientStub) Drain() error { return nil }
func (c runtimeClientStub) Close()       {}

func assertIssuedServiceAccessToken(
	t *testing.T,
	runtimeDeps authRuntime,
	accessToken string,
	wantSubject string,
	wantRoles []string,
) {
	t.Helper()

	if accessToken == "" {
		t.Fatal("AccessToken is empty, want issued token")
	}

	claims := mustVerifyAccessToken(t, runtimeDeps, accessToken)
	if claims.Subject != wantSubject {
		t.Fatalf("claims subject = %q, want %q", claims.Subject, wantSubject)
	}
	assertClaimRoles(t, claims.Roles, wantRoles)
}

func mustVerifyAccessToken(t *testing.T, runtimeDeps authRuntime, accessToken string) authtoken.AccessClaims {
	t.Helper()

	claims, err := runtimeDeps.Tokens.Verifier.Verify(accessToken)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}

	return claims
}

func assertClaimRoles(t *testing.T, got []string, want []string) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("len(claims roles) = %d, want %d; got=%#v", len(got), len(want), got)
	}

	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("claims roles[%d] = %q, want %q; got=%#v", index, got[index], want[index], got)
		}
	}
}

func TestHandleLoginRPCIssuesTokens(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{
		Code:     pamauth.OutcomeAuthenticated,
		Username: "testuser",
	})

	response, err := handleLoginRPC(runtimeDeps, rpcEnvelope(t, authcontract.LoginRequest{
		Username:  "testuser",
		Password:  "testpassword",
		UserAgent: "lite-nas-test",
	}))
	if err != nil {
		t.Fatalf("handleLoginRPC() error = %v", err)
	}

	if response.Status != authcontract.StatusAuthenticated {
		t.Fatalf("Status = %q, want %q", response.Status, authcontract.StatusAuthenticated)
	}
	if response.AccessToken == "" || response.RefreshToken == "" {
		t.Fatalf("tokens = (%q, %q), want both set", response.AccessToken, response.RefreshToken)
	}
	if runtimeDeps.RefreshStore.Len() != 1 {
		t.Fatalf("refresh store len = %d, want 1", runtimeDeps.RefreshStore.Len())
	}
}

func TestHandleLoginRPCReturnsDeniedForPAMDenial(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{
		Code:     pamauth.OutcomeDenied,
		Username: "testuser",
	})

	response, err := handleLoginRPC(runtimeDeps, rpcEnvelope(t, authcontract.LoginRequest{
		Username:  "testuser",
		Password:  "wrong",
		UserAgent: "lite-nas-test",
	}))
	if err != nil {
		t.Fatalf("handleLoginRPC() error = %v", err)
	}
	if response.Status != authcontract.StatusDenied {
		t.Fatalf("Status = %q, want %q", response.Status, authcontract.StatusDenied)
	}
}

func TestHandleRefreshRPCRotatesRefreshToken(t *testing.T) {
	t.Parallel()

	runtimeDeps, loginResponse := loginRPCFixture(t)

	refreshResponse, err := handleRefreshRPC(runtimeDeps, rpcEnvelope(t, authcontract.RefreshRequest{
		RefreshToken: loginResponse.RefreshToken,
		UserAgent:    "lite-nas-test",
	}))
	if err != nil {
		t.Fatalf("handleRefreshRPC() error = %v", err)
	}
	if refreshResponse.AccessToken == "" || refreshResponse.RefreshToken == "" {
		t.Fatalf("refresh tokens = (%q, %q), want both set", refreshResponse.AccessToken, refreshResponse.RefreshToken)
	}
}

func TestHandleLogoutRPCRevokesRefreshToken(t *testing.T) {
	t.Parallel()

	runtimeDeps, loginResponse := loginRPCFixture(t)

	logoutResponse, err := handleLogoutRPC(runtimeDeps, rpcEnvelope(t, authcontract.LogoutRequest{
		RefreshToken: loginResponse.RefreshToken,
		UserAgent:    "lite-nas-test",
	}))
	if err != nil {
		t.Fatalf("handleLogoutRPC() error = %v", err)
	}
	if !logoutResponse.LoggedOut {
		t.Fatal("LoggedOut = false, want true")
	}
}

func TestHandleValidateAccessTokenRPCReturnsAuthenticated(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})
	accessToken, issued := issueAccessToken(runtimeDeps, "testuser", "testuser", nil, "", "moments")
	if !issued {
		t.Fatal("issueAccessToken() failed")
	}

	response, err := handleValidateAccessTokenRPC(runtimeDeps, rpcEnvelope(t, authcontract.ValidateAccessTokenRequest{
		AccessToken: accessToken,
	}))
	if err != nil {
		t.Fatalf("handleValidateAccessTokenRPC() error = %v", err)
	}

	if !response.Valid {
		t.Fatal("Valid = false, want true")
	}
	if response.Username != "testuser" {
		t.Fatalf("Username = %q, want testuser", response.Username)
	}
	if response.Application != "moments" {
		t.Fatalf("Application = %q, want moments", response.Application)
	}
}

// TestHandleRefreshPreservesApplicationClaim keeps the session app identity across rotation.
func TestHandleRefreshPreservesApplicationClaim(t *testing.T) {
	runtimeDeps, loginResponse := loginRPCFixture(t)
	refreshed, err := handleRefreshRPC(runtimeDeps, rpcEnvelope(t, authcontract.RefreshRequest{
		RefreshToken: loginResponse.RefreshToken,
		UserAgent:    "lite-nas-test",
	}))
	if err != nil {
		t.Fatalf("handleRefreshRPC() error = %v", err)
	}
	claims, err := runtimeDeps.Tokens.Verifier.Verify(refreshed.AccessToken)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if claims.Application != "admin-panel" {
		t.Fatalf("refreshed application = %q, want admin-panel", claims.Application)
	}
}

// TestHandleLoginSignsRequestedApplication includes the server-selected app in its access token.
func TestHandleLoginSignsRequestedApplication(t *testing.T) {
	runtimeDeps := authRuntimeFixture(t, pamauth.Result{Code: pamauth.OutcomeAuthenticated, Username: "testuser"})
	response, err := handleLoginRPC(runtimeDeps, rpcEnvelope(t, authcontract.LoginRequest{
		Username: "testuser", Password: "testpassword", UserAgent: "lite-nas-test", Source: "moments",
	}))
	if err != nil {
		t.Fatalf("handleLoginRPC() error = %v", err)
	}
	if response.AccessToken == "" {
		t.Fatalf("login response = %#v, want an access token", response)
	}
	claims, err := runtimeDeps.Tokens.Verifier.Verify(response.AccessToken)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if claims.Application != "moments" {
		t.Fatalf("application claim = %q, want moments", claims.Application)
	}
}

// TestRevokeSessionRejectsItsAccessToken covers live session revocation.
func TestRevokeSessionRejectsItsAccessToken(t *testing.T) {
	runtimeDeps, login := loginRPCFixture(t)
	claims, err := runtimeDeps.Tokens.Verifier.Verify(login.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	adminToken, issued := issueAccessToken(runtimeDeps, "admin", "admin", []string{"admin"}, "")
	if !issued {
		t.Fatal("admin token issuance failed")
	}
	response, err := handleRevokeSessionRPC(runtimeDeps, rpcEnvelope(t, authcontract.RevokeSessionRequest{AccessToken: adminToken, SessionID: claims.SessionID}))
	if err != nil || !response.Revoked {
		t.Fatalf("revoke = %#v, %v", response, err)
	}
	validated, err := handleValidateAccessTokenRPC(runtimeDeps, rpcEnvelope(t, authcontract.ValidateAccessTokenRequest{AccessToken: login.AccessToken}))
	if err != nil {
		t.Fatal(err)
	}
	if validated.Valid {
		t.Fatal("revoked access token accepted")
	}
}

// TestListSessionsReturnsLoginSession covers administrator session discovery.
func TestListSessionsReturnsLoginSession(t *testing.T) {
	runtimeDeps, login := loginRPCFixture(t)
	claims, err := runtimeDeps.Tokens.Verifier.Verify(login.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	adminToken, issued := issueAccessToken(runtimeDeps, "admin", "admin", []string{"admin"}, "")
	if !issued {
		t.Fatal("admin token issuance failed")
	}
	response, err := handleListSessionsRPC(runtimeDeps, rpcEnvelope(t, authcontract.ListSessionsRequest{AccessToken: adminToken}))
	if err != nil {
		t.Fatal(err)
	}
	if len(response.Sessions) != 1 || response.Sessions[0].SessionID != claims.SessionID {
		t.Fatalf("sessions = %#v, want login session", response.Sessions)
	}
	if response.Sessions[0].Source != "admin-panel" {
		t.Fatalf("source = %q, want admin-panel", response.Sessions[0].Source)
	}
}

// TestRevokeSessionRequiresAdministrator covers the revocation RPC authorization boundary.
func TestRevokeSessionRequiresAdministrator(t *testing.T) {
	runtimeDeps, login := loginRPCFixture(t)
	claims, err := runtimeDeps.Tokens.Verifier.Verify(login.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	response, err := handleRevokeSessionRPC(runtimeDeps, rpcEnvelope(t, authcontract.RevokeSessionRequest{AccessToken: login.AccessToken, SessionID: claims.SessionID}))
	if err != nil {
		t.Fatal(err)
	}
	if response.Revoked {
		t.Fatal("non-administrator revoked session")
	}
}

// TestRevokeSessionRejectsRefreshToken covers refresh credential invalidation.
func TestRevokeSessionRejectsRefreshToken(t *testing.T) {
	runtimeDeps, login := loginRPCFixture(t)
	claims, err := runtimeDeps.Tokens.Verifier.Verify(login.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	adminToken, issued := issueAccessToken(runtimeDeps, "admin", "admin", []string{"admin"}, "")
	if !issued {
		t.Fatal("admin token issuance failed")
	}
	response, err := handleRevokeSessionRPC(runtimeDeps, rpcEnvelope(t, authcontract.RevokeSessionRequest{AccessToken: adminToken, SessionID: claims.SessionID}))
	if err != nil || !response.Revoked {
		t.Fatalf("revoke = %#v, %v", response, err)
	}
	refreshed, err := handleRefreshRPC(runtimeDeps, rpcEnvelope(t, authcontract.RefreshRequest{RefreshToken: login.RefreshToken, UserAgent: "lite-nas-test"}))
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.AccessToken != "" {
		t.Fatal("revoked refresh token accepted")
	}
}

func TestHandleServiceTokenLoginRPCIssuesServiceTokenPair(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})
	response, err := handleServiceTokenLoginRPC(runtimeDeps, rpcEnvelope(t, authcontract.ServiceTokenLoginRequest{
		Service: "web-gateway",
	}))
	if err != nil {
		t.Fatalf("handleServiceTokenLoginRPC() error = %v", err)
	}
	if response.AccessToken == "" || response.RefreshToken == "" {
		t.Fatalf("response tokens = (%q, %q), want both set", response.AccessToken, response.RefreshToken)
	}
	if response.ExpiresAt.IsZero() {
		t.Fatal("ExpiresAt is zero, want set")
	}
}

func TestHandleServiceTokenLoginRPCUsesRBACRolesForServiceIdentity(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})
	runtimeDeps.Client = runtimeClientStub{
		response: rbaccontract.GetSubjectRolesResponse{
			UID:    "lite-nas-sec-log-mgr-cli",
			Groups: []string{"lite-nas-security"},
		},
	}

	response, err := handleServiceTokenLoginRPC(runtimeDeps, rpcEnvelope(t, authcontract.ServiceTokenLoginRequest{
		Service: "lite-nas-sec-log-mgr-cli",
	}))
	if err != nil {
		t.Fatalf("handleServiceTokenLoginRPC() error = %v", err)
	}

	assertIssuedServiceAccessToken(
		t,
		runtimeDeps,
		response.AccessToken,
		"lite-nas-sec-log-mgr-cli",
		[]string{"lite-nas-security"},
	)
}

func TestHandleServiceTokenRefreshRPCRotatesServiceTokenPair(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})
	loginResponse, err := handleServiceTokenLoginRPC(runtimeDeps, rpcEnvelope(t, authcontract.ServiceTokenLoginRequest{
		Service: "web-gateway",
	}))
	if err != nil {
		t.Fatalf("handleServiceTokenLoginRPC() error = %v", err)
	}

	refreshResponse, err := handleServiceTokenRefreshRPC(runtimeDeps, rpcEnvelope(t, authcontract.ServiceTokenRefreshRequest{
		Service:      "web-gateway",
		RefreshToken: loginResponse.RefreshToken,
	}))
	if err != nil {
		t.Fatalf("handleServiceTokenRefreshRPC() error = %v", err)
	}
	if refreshResponse.AccessToken == "" || refreshResponse.RefreshToken == "" {
		t.Fatalf("refresh tokens = (%q, %q), want both set", refreshResponse.AccessToken, refreshResponse.RefreshToken)
	}
	if refreshResponse.RefreshToken == loginResponse.RefreshToken {
		t.Fatal("refresh token was not rotated")
	}
}

func TestHandleRefreshRPCReturnsEmptyForUnknownRefreshToken(t *testing.T) {
	t.Parallel()

	response, err := handleRefreshRPC(
		authRuntimeFixture(t, pamauth.Result{}),
		rpcEnvelope(t, authcontract.RefreshRequest{RefreshToken: "unknown", UserAgent: "lite-nas-test"}),
	)
	if err != nil {
		t.Fatalf("handleRefreshRPC() error = %v", err)
	}
	if response.AccessToken != "" || response.RefreshToken != "" {
		t.Fatalf("response = %#v, want empty", response)
	}
}

func TestHandleLogoutRPCReturnsFalseForUnknownRefreshToken(t *testing.T) {
	t.Parallel()

	response, err := handleLogoutRPC(
		authRuntimeFixture(t, pamauth.Result{}),
		rpcEnvelope(t, authcontract.LogoutRequest{RefreshToken: "unknown", UserAgent: "lite-nas-test"}),
	)
	if err != nil {
		t.Fatalf("handleLogoutRPC() error = %v", err)
	}
	if response.LoggedOut {
		t.Fatal("LoggedOut = true, want false")
	}
}

func TestHandleValidateAccessTokenRPCReturnsDeniedForInvalidToken(t *testing.T) {
	t.Parallel()

	response, err := handleValidateAccessTokenRPC(
		authRuntimeFixture(t, pamauth.Result{}),
		rpcEnvelope(t, authcontract.ValidateAccessTokenRequest{AccessToken: "invalid"}),
	)
	if err != nil {
		t.Fatalf("handleValidateAccessTokenRPC() error = %v", err)
	}
	if response.Valid || response.Status != authcontract.StatusDenied {
		t.Fatalf("response = %#v, want denied", response)
	}
}

func TestHandleLoginRPCRejectsMalformedPayload(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})
	badEnvelope := messaging.Envelope{Payload: []byte("{")}

	loginResponse, err := handleLoginRPC(runtimeDeps, badEnvelope)
	if err != nil {
		t.Fatalf("handleLoginRPC() error = %v", err)
	}
	if loginResponse.Status != authcontract.StatusDenied {
		t.Fatalf("login status = %q, want denied", loginResponse.Status)
	}
}

func TestHandleLoginRPCRejectsInvalidPayload(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{
		Code:     pamauth.OutcomeAuthenticated,
		Username: "testuser",
	})

	loginResponse, err := handleLoginRPC(runtimeDeps, rpcEnvelope(t, authcontract.LoginRequest{
		Password: "testpassword",
	}))
	if err != nil {
		t.Fatalf("handleLoginRPC() error = %v", err)
	}
	if loginResponse.Status != authcontract.StatusDenied {
		t.Fatalf("login status = %q, want denied", loginResponse.Status)
	}
	if runtimeDeps.RefreshStore.Len() != 0 {
		t.Fatalf("refresh store len = %d, want 0", runtimeDeps.RefreshStore.Len())
	}
}

func TestHandleRefreshRPCRejectsMalformedPayload(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})
	badEnvelope := messaging.Envelope{Payload: []byte("{")}

	refreshResponse, err := handleRefreshRPC(runtimeDeps, badEnvelope)
	if err != nil {
		t.Fatalf("handleRefreshRPC() error = %v", err)
	}
	if refreshResponse.AccessToken != "" || refreshResponse.RefreshToken != "" {
		t.Fatalf("refresh response = %#v, want empty", refreshResponse)
	}
}

func TestHandleRefreshRPCRejectsInvalidPayload(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})

	refreshResponse, err := handleRefreshRPC(runtimeDeps, rpcEnvelope(t, authcontract.RefreshRequest{}))
	if err != nil {
		t.Fatalf("handleRefreshRPC() error = %v", err)
	}
	if refreshResponse.AccessToken != "" || refreshResponse.RefreshToken != "" {
		t.Fatalf("refresh response = %#v, want empty", refreshResponse)
	}
}

func TestHandleLogoutRPCRejectsMalformedPayload(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})
	badEnvelope := messaging.Envelope{Payload: []byte("{")}

	logoutResponse, err := handleLogoutRPC(runtimeDeps, badEnvelope)
	if err != nil {
		t.Fatalf("handleLogoutRPC() error = %v", err)
	}
	if logoutResponse.LoggedOut {
		t.Fatal("logout LoggedOut = true, want false")
	}
}

func TestHandleLogoutRPCRejectsInvalidPayload(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})

	logoutResponse, err := handleLogoutRPC(runtimeDeps, rpcEnvelope(t, authcontract.LogoutRequest{}))
	if err != nil {
		t.Fatalf("handleLogoutRPC() error = %v", err)
	}
	if logoutResponse.LoggedOut {
		t.Fatal("logout LoggedOut = true, want false")
	}
}

func TestHandleValidateAccessTokenRPCRejectsInvalidPayload(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})

	response, err := handleValidateAccessTokenRPC(runtimeDeps, rpcEnvelope(t, authcontract.ValidateAccessTokenRequest{}))
	if err != nil {
		t.Fatalf("handleValidateAccessTokenRPC() error = %v", err)
	}
	if response.Valid || response.Status != authcontract.StatusDenied {
		t.Fatalf("response = %#v, want denied", response)
	}
}

func TestDecodeRPCRequestUsesInjectedValidator(t *testing.T) {
	t.Parallel()

	request := authcontract.LoginRequest{}
	validator := &recordingRequestValidator{valid: false}

	if decodeRPCRequest(rpcEnvelope(t, authcontract.LoginRequest{Username: "testuser"}), &request, validator) {
		t.Fatal("decodeRPCRequest() = true, want false")
	}
	if !validator.called {
		t.Fatal("validator was not called")
	}
}

func TestAuthStatusFromPAMMapsPasswordChangeRequired(t *testing.T) {
	t.Parallel()

	if got := authStatusFromPAM(pamauth.OutcomePasswordChangeNeeded); got != authcontract.StatusPasswordChangeRequired {
		t.Fatalf("authStatusFromPAM() = %q, want %q", got, authcontract.StatusPasswordChangeRequired)
	}
}

func TestAuthMessagesFromPAMConvertsMessages(t *testing.T) {
	t.Parallel()

	got := authMessagesFromPAM([]pamauth.Message{
		{Level: pamauth.MessageLevelInfo, Text: "hello"},
		{Level: pamauth.MessageLevelWarn, Text: "careful"},
	})
	if len(got) != 2 {
		t.Fatalf("len(messages) = %d, want 2", len(got))
	}
	if got[0].Level != authcontract.MessageLevelInfo || got[1].Level != authcontract.MessageLevelWarn {
		t.Fatalf("message levels = %#v, want info/warn", got)
	}
}

func TestRegisterRPCHandlersRegistersAuthSubjects(t *testing.T) {
	t.Parallel()

	server := &runtimeRecordingServer{}
	if err := registerRPCHandlers(server, authRuntimeFixture(t, pamauth.Result{})); err != nil {
		t.Fatalf("registerRPCHandlers() error = %v", err)
	}

	for _, subject := range []string{
		authcontract.LoginRPCSubject,
		authcontract.RefreshRPCSubject,
		authcontract.LogoutRPCSubject,
		authcontract.ValidateAccessTokenRPCSubject,
		authcontract.RevokeLoginSessionsRPCSubject,
		authcontract.ServiceTokenLoginRPCSubject,
		authcontract.IntegrityServiceLoginRPCSubject,
		authcontract.ServiceTokenRefreshRPCSubject,
		authcontract.IntegrityServiceRefreshRPCSubject,
	} {
		if server.handlers[subject] == nil {
			t.Fatalf("handler for %q was not registered", subject)
		}
	}
}

func TestRegisterRPCHandlersReturnsRegistrationError(t *testing.T) {
	t.Parallel()

	expectedErr := errors.New("register failed")
	server := &runtimeRecordingServer{
		errs: map[string]error{authcontract.LoginRPCSubject: expectedErr},
	}
	if err := registerRPCHandlers(server, authRuntimeFixture(t, pamauth.Result{})); !errors.Is(err, expectedErr) {
		t.Fatalf("registerRPCHandlers() error = %v, want %v", err, expectedErr)
	}
}

// TestRegisterRPCHandlersStopsAtEachFailedSubject checks startup error propagation.
func TestRegisterRPCHandlersStopsAtEachFailedSubject(t *testing.T) {
	for _, subject := range []string{
		authcontract.PasswordChangeStartRPCSubject,
		authcontract.PasswordChangeReplyRPCSubject,
		authcontract.RefreshRPCSubject,
		authcontract.LogoutRPCSubject,
		authcontract.ValidateAccessTokenRPCSubject,
		authcontract.CaptionGrantIssueRPCSubject,
		authcontract.CaptionGrantValidateRPCSubject,
		authcontract.CaptionGrantRevokeRPCSubject,
		authcontract.ServiceTokenLoginRPCSubject,
		authcontract.IntegrityServiceLoginRPCSubject,
		authcontract.ServiceTokenRefreshRPCSubject,
		authcontract.IntegrityServiceRefreshRPCSubject,
		authcontract.SetLockdownRPCSubject,
	} {
		t.Run(subject, func(t *testing.T) {
			failure := errors.New("registration failed")
			server := &runtimeRecordingServer{errs: map[string]error{subject: failure}}
			if err := registerRPCHandlers(server, authRuntimeFixture(t, pamauth.Result{})); !errors.Is(err, failure) {
				t.Fatalf("registration error = %v, want %v", err, failure)
			}
		})
	}
}

// TestRegisteredRPCHandlersRejectMalformedPayloads checks every NATS adapter boundary.
func TestRegisteredRPCHandlersRejectMalformedPayloads(t *testing.T) {
	server := &runtimeRecordingServer{}
	if err := registerRPCHandlers(server, authRuntimeFixture(t, pamauth.Result{})); err != nil {
		t.Fatalf("register handlers: %v", err)
	}
	for subject, handler := range server.handlers {
		t.Run(subject, func(t *testing.T) {
			_, err := handler(t.Context(), messaging.Envelope{Payload: []byte("{")})
			if (err != nil) != (subject == authcontract.SetLockdownRPCSubject) {
				t.Fatalf("malformed payload error = %v for %s", err, subject)
			}
		})
	}
}

func TestResolvePrincipalRolesReturnsFallbackOnRPCFailure(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{})
	runtimeDeps.Client = runtimeClientStub{err: errors.New("rbac unavailable")}

	subject, roles := resolvePrincipalRoles(runtimeDeps, "testuser")
	if subject != "testuser" {
		t.Fatalf("subject = %q, want testuser", subject)
	}
	if len(roles) != 0 {
		t.Fatalf("roles = %#v, want empty", roles)
	}
}

func TestLoginDoesNotIssueTokensWithoutResolvedIdentity(t *testing.T) {
	for name, stub := range map[string]runtimeClientStub{
		"RPC failure": {err: errors.New("rbac unavailable")},
		"empty reply": {},
	} {
		t.Run(name, func(t *testing.T) {
			deps := authRuntimeFixture(t, pamauth.Result{Code: pamauth.OutcomeAuthenticated, Username: "testuser"})
			deps.Client = stub
			response, err := handleLoginRPC(deps, rpcEnvelope(t, authcontract.LoginRequest{
				Username: "testuser", Password: "testpassword", UserAgent: "lite-nas-test",
			}))
			if err != nil || response.Status != authcontract.StatusServiceUnavailable {
				t.Fatalf("login status = %q, error = %v, want service unavailable", response.Status, err)
			}
			if response.AccessToken != "" || response.RefreshToken != "" || deps.RefreshStore.Len() != 0 {
				t.Fatal("login issued a session before resolving the user's identity")
			}
		})
	}
}

func TestLoginRequiresUsernameFromPAM(t *testing.T) {
	deps := authRuntimeFixture(t, pamauth.Result{Code: pamauth.OutcomeAuthenticated})
	response, err := handleLoginRPC(deps, rpcEnvelope(t, authcontract.LoginRequest{
		Username: "testuser", Password: "testpassword", UserAgent: "lite-nas-test",
	}))
	if err != nil || response.Status != authcontract.StatusServiceUnavailable {
		t.Fatalf("login status = %q, error = %v, want service unavailable", response.Status, err)
	}
	if response.AccessToken != "" || response.RefreshToken != "" || deps.RefreshStore.Len() != 0 {
		t.Fatal("login issued a session without a username from PAM")
	}
}

type retryRoleClient struct {
	runtimeClientStub
	attempts int
}

func (c *retryRoleClient) Request(ctx context.Context, subject string, request any, response any) error {
	c.attempts++
	if c.attempts == 1 {
		return context.DeadlineExceeded
	}
	return c.runtimeClientStub.Request(ctx, subject, request, response)
}

func TestLoginRetriesTransientRoleLookupFailure(t *testing.T) {
	deps := authRuntimeFixture(t, pamauth.Result{Code: pamauth.OutcomeAuthenticated, Username: "testuser"})
	client := &retryRoleClient{runtimeClientStub: runtimeClientStub{
		response: rbaccontract.GetSubjectRolesResponse{UID: "1002", Groups: []string{"lite-nas-operator"}},
	}}
	deps.Client = client
	response, err := handleLoginRPC(deps, rpcEnvelope(t, authcontract.LoginRequest{
		Username: "testuser", Password: "testpassword", UserAgent: "lite-nas-test",
	}))
	assertLoginIssued(t, response, err)
	assertAccessTokenClaims(t, deps, response.AccessToken, "1002", 1)
	if client.attempts != 2 {
		t.Fatalf("role lookup attempts = %d, want 2", client.attempts)
	}
}

func TestRefreshCanRetryWithSameTokenAfterRoleLookupFailure(t *testing.T) {
	deps, login := loginRPCFixture(t)
	client := deps.Client
	deps.Client = runtimeClientStub{err: errors.New("rbac unavailable")}
	request := rpcEnvelope(t, authcontract.RefreshRequest{
		RefreshToken: login.RefreshToken, UserAgent: "lite-nas-test",
	})

	failed, err := handleRefreshRPC(deps, request)
	if err == nil || failed.AccessToken != "" || failed.RefreshToken != "" {
		t.Fatal("refresh should report a role lookup error without issuing tokens")
	}

	deps.Client = client
	recovered, err := handleRefreshRPC(deps, request)
	if err != nil || recovered.AccessToken == "" || recovered.RefreshToken == "" || recovered.RefreshToken == login.RefreshToken {
		t.Fatalf("original refresh token could not be rotated after recovery: %v", err)
	}
}

func TestHandleLoginRPCResolvesAuthenticatedUsernameBeforeIssuingToken(t *testing.T) {
	t.Parallel()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{
		Code:     pamauth.OutcomeAuthenticated,
		Username: "authenticated-user",
	})
	runtimeDeps.Client = runtimeClientStub{
		expectedUsername: "authenticated-user",
		response: rbaccontract.GetSubjectRolesResponse{
			UID:    "1002",
			Groups: []string{"wheel", "lite-nas-operator"},
		},
	}

	response, err := handleLoginRPC(runtimeDeps, rpcEnvelope(t, authcontract.LoginRequest{
		Username:  "submitted-user",
		Password:  "testpassword",
		UserAgent: "lite-nas-test",
		Source:    "admin-panel",
	}))
	assertLoginIssued(t, response, err)
	claims := mustVerifyAccessToken(t, runtimeDeps, response.AccessToken)
	if claims.Login != "authenticated-user" || claims.Subject != "1002" {
		t.Fatalf("issued identity = %q (%q), want authenticated-user (1002)", claims.Login, claims.Subject)
	}
	assertClaimRoles(t, claims.Roles, []string{"wheel", "lite-nas-operator"})
}

func assertLoginIssued(t *testing.T, response authcontract.LoginResponse, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("handleLoginRPC() error = %v", err)
	}
	if response.Status != authcontract.StatusAuthenticated || response.AccessToken == "" {
		t.Fatalf("login response = %#v, want authenticated with token", response)
	}
}

func assertAccessTokenClaims(t *testing.T, runtimeDeps authRuntime, token string, wantSubject string, wantRoles int) {
	t.Helper()

	claims, verifyErr := runtimeDeps.Tokens.Verifier.Verify(token)
	if verifyErr != nil {
		t.Fatalf("Verify() error = %v", verifyErr)
	}
	if claims.Subject != wantSubject {
		t.Fatalf("claims subject = %q, want %s", claims.Subject, wantSubject)
	}
	if len(claims.Roles) != wantRoles {
		t.Fatalf("claims roles = %#v, want %d roles", claims.Roles, wantRoles)
	}
}

func authRuntimeFixture(t *testing.T, authResult pamauth.Result) authRuntime {
	t.Helper()

	publicKey, privateKey := cryptotest.MustGenerateEd25519Key(t)
	issuer, err := authtoken.NewIssuer(authtoken.IssuerOptions{
		Issuer:         "lite-nas-auth",
		Audience:       "lite-nas-management-api",
		AccessLifetime: 15 * time.Minute,
	}, privateKey)
	if err != nil {
		t.Fatalf("NewIssuer() error = %v", err)
	}
	verifier, err := authtoken.NewVerifier(authtoken.VerifierOptions{
		Issuer:    "lite-nas-auth",
		Audience:  "lite-nas-management-api",
		ClockSkew: 30 * time.Second,
	}, publicKey)
	if err != nil {
		t.Fatalf("NewVerifier() error = %v", err)
	}

	return authRuntime{
		Auth: modules.Auth{
			ServiceName: "litenas-auth",
			Authenticator: runtimeAuthenticatorStub{
				result: authResult,
			},
		},
		Tokens: authTokenRuntime{
			Issuer:        issuer,
			ServiceIssuer: mustNewServiceIssuer(t, privateKey),
			Verifier:      verifier,
		},
		RefreshStore:      sessions.NewStore(time.Now, sessions.StoreOptions{}),
		ServiceTokenStore: newServiceTokenStore(time.Now),
		Validator:         newRequestValidator(),
		Client:            runtimeClientStub{response: rbaccontract.GetSubjectRolesResponse{UID: "1000"}},
	}
}

func mustNewServiceIssuer(t *testing.T, privateKey []byte) authtoken.Issuer {
	t.Helper()

	issuer, err := authtoken.NewIssuer(authtoken.IssuerOptions{
		Issuer:         "lite-nas-auth",
		Audience:       "lite-nas-management-api",
		AccessLifetime: serviceTokenTTL,
	}, privateKey)
	if err != nil {
		t.Fatalf("NewIssuer(service token) error = %v", err)
	}

	return issuer
}

// recordingRequestValidator is a test double for injected RPC validation.
type recordingRequestValidator struct {
	// called records whether Struct was invoked by decodeRPCRequest.
	called bool
	// valid controls whether Struct accepts or rejects the request.
	valid bool
}

// Struct records validation and returns the configured validation outcome.
func (v *recordingRequestValidator) Struct(any) error {
	v.called = true
	if v.valid {
		return nil
	}

	return errors.New("invalid request")
}

func rpcEnvelope(t *testing.T, request any) messaging.Envelope {
	t.Helper()

	payload, err := json.Marshal(request)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	return messaging.Envelope{Payload: payload}
}

func loginRPCFixture(t *testing.T) (authRuntime, authcontract.LoginResponse) {
	t.Helper()

	runtimeDeps := authRuntimeFixture(t, pamauth.Result{
		Code:     pamauth.OutcomeAuthenticated,
		Username: "testuser",
	})
	loginResponse, err := handleLoginRPC(runtimeDeps, rpcEnvelope(t, authcontract.LoginRequest{
		Username:  "testuser",
		Password:  "testpassword",
		UserAgent: "lite-nas-test",
		Source:    "admin-panel",
	}))
	if err != nil {
		t.Fatalf("handleLoginRPC() error = %v", err)
	}

	return runtimeDeps, loginResponse
}

func TestIntegrityServiceLoginRequiresDedicatedSubject(t *testing.T) {
	deps := authRuntimeFixture(t, pamauth.Result{})
	envelope := rpcEnvelope(t, authcontract.ServiceTokenLoginRequest{Service: authcontract.IntegrityServiceLogin})
	envelope.Subject = authcontract.ServiceTokenLoginRPCSubject

	response, err := handleServiceTokenLoginRPC(deps, envelope)
	if err != nil || response.AccessToken != "" {
		t.Fatalf("generic login issued an Integrity token: issued=%v, error=%v", response.AccessToken != "", err)
	}
}
