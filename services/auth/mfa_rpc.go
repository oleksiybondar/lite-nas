package main

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	authcontract "lite-nas/shared/contracts/auth"
	"lite-nas/shared/messaging"
	"lite-nas/shared/pamauth"
)

const (
	mfaDirectory        = "/var/lib/lite-nas-auth/mfa"
	mfaPendingDirectory = "/var/lib/lite-nas-auth/mfa-pending"
	mfaSetupLifetime    = 10 * time.Minute
)

var (
	mfaLogin = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
	mfaCode  = regexp.MustCompile(`^[0-9]{6}$`)
)

// mfaEnrollment serializes settings mutations while PAM reads or updates its own files.
type mfaEnrollment struct {
	mu             sync.Mutex
	verify         pamauth.Authenticator
	reauthenticate pamauth.Authenticator
}

// handleMFARPC applies a validated self-service action to the token owner's account.
func handleMFARPC(deps authRuntime, envelope messaging.Envelope) (authcontract.MFAResponse, error) {
	denied := authcontract.MFAResponse{Status: authcontract.StatusDenied}
	var request authcontract.MFARequest
	if !decodeRPCRequest(envelope, &request, deps.Validator) || deps.MFA == nil || lockdownActive(deps) {
		return denied, nil
	}
	claims, valid := verifyAccessToken(deps, request.AccessToken)
	if !valid || !mfaLogin.MatchString(claims.Login) {
		return denied, nil
	}
	result, err := deps.MFA.apply(deps, claims.Login, request.Input)
	if err != nil {
		deps.Log.Error("MFA settings operation failed", "action", request.Input.Action, "account", claims.Login, "error", err)
		return authcontract.MFAResponse{Status: authcontract.StatusServiceUnavailable}, nil
	}
	return result, nil
}

// apply requires a fresh password for changes and the existing OTP for removal.
func (m *mfaEnrollment) apply(deps authRuntime, login string, input authcontract.MFAInput) (authcontract.MFAResponse, error) {
	denied := authcontract.MFAResponse{Status: authcontract.StatusDenied}
	activePath := filepath.Join(mfaDirectory, login)
	pendingPath := filepath.Join(mfaPendingDirectory, login)
	before, err := os.Stat(activePath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return denied, err
	}
	active := before != nil
	result := authcontract.MFAResponse{Status: authcontract.StatusAuthenticated, Enabled: active}
	if input.Action == "status" {
		return result, nil
	}
	if input.Password == "" || active != (input.Action == "disable") ||
		(input.Action != "start" && !mfaCode.MatchString(input.Code)) {
		return denied, nil
	}

	credentials := pamauth.AuthenticateRequest{Username: login, Password: input.Password}
	if active {
		credentials.VerificationCode = input.Code
	}
	check, err := m.reauthenticate.Authenticate(credentials)
	if err != nil || check.Code != pamauth.OutcomeAuthenticated {
		return denied, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	now, err := os.Stat(activePath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return denied, err
	}
	if active != (now != nil) || active && !os.SameFile(before, now) || lockdownActive(deps) {
		return denied, nil
	}
	switch input.Action {
	case "start":
		result.Key, err = startMFASetup(pendingPath)
		return result, err
	case "confirm":
		info, err := os.Stat(filepath.Join(pendingPath, "started"))
		if errors.Is(err, fs.ErrNotExist) {
			return denied, nil
		}
		if err != nil {
			return denied, err
		}
		if time.Since(info.ModTime()) > mfaSetupLifetime {
			return denied, nil
		}
		check, err := m.verify.Authenticate(pamauth.AuthenticateRequest{Username: login, VerificationCode: input.Code})
		if err != nil || check.Code != pamauth.OutcomeAuthenticated {
			return denied, err
		}
		if err := os.Remove(filepath.Join(pendingPath, "started")); err != nil {
			return denied, err
		}
		if err := os.Rename(pendingPath, activePath); err != nil {
			return denied, err
		}
		result.Enabled = true
	case "disable":
		// Move the entire directory so a concurrent PAM write to the old path
		// cannot recreate the enrollment after it was removed.
		retired, err := os.MkdirTemp(mfaDirectory, ".retired-")
		if err != nil {
			return denied, err
		}
		defer os.RemoveAll(retired)
		if err := os.Rename(activePath, filepath.Join(retired, "enrollment")); err != nil {
			return denied, err
		}
		deps.Log.Error("security_audit event=mfa_disabled user=" + login)
		result.Enabled = false
	}
	return result, nil
}

// startMFASetup writes an inactive Google Authenticator record with an independent key.
func startMFASetup(path string) (string, error) {
	var secret [20]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	key := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret[:])
	if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	record := key + "\n\" TOTP_AUTH\n\" WINDOW_SIZE 3\n\" RATE_LIMIT 3 30\n\" DISALLOW_REUSE\n"
	if err := os.WriteFile(filepath.Join(path, "secret"), []byte(record), 0o600); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(path, "started"), nil, 0o600); err != nil {
		return "", err
	}
	if err := os.Chtimes(filepath.Join(path, "started"), time.Now(), time.Now()); err != nil {
		return "", err
	}
	return key, nil
}

// registerMFARPC binds self-service changes to the authenticated settings subject.
func registerMFARPC(server messaging.Server, deps authRuntime) error {
	return server.RegisterRPC(authcontract.MFARPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		return handleMFARPC(deps, envelope)
	})
}
