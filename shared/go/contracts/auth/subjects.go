package auth

const (
	LoginRPCSubject               = "auth.rpc.login"
	RefreshRPCSubject             = "auth.rpc.refresh"
	LogoutRPCSubject              = "auth.rpc.logout"
	PasswordChangeStartRPCSubject = "auth.rpc.password_change.start"
	PasswordChangeReplyRPCSubject = "auth.rpc.password_change.reply"
	// ServiceTokenLoginRPCSubject mints a long-lived service-to-service token pair.
	// #nosec G101 -- NATS subject name, not a credential.
	ServiceTokenLoginRPCSubject = "auth.rpc.service_token.login"
	// ServiceTokenRefreshRPCSubject rotates a service-to-service token pair.
	// #nosec G101 -- NATS subject name, not a credential.
	ServiceTokenRefreshRPCSubject = "auth.rpc.service_token.refresh"
	// IntegrityServiceLoginRPCSubject and IntegrityServiceRefreshRPCSubject are
	// restricted to the Integrity NATS identity by the broker.
	IntegrityServiceLoginRPCSubject   = "auth.rpc.integrity.login"
	IntegrityServiceRefreshRPCSubject = "auth.rpc.integrity.refresh"
	IntegrityServiceLogin             = "lite-nas-integrity"
	// CaptionGrantIssueRPCSubject creates a job-bound File Service read grant.
	CaptionGrantIssueRPCSubject = "auth.rpc.caption_grant.issue"
	// CaptionGrantValidateRPCSubject checks a grant for one File Service path.
	CaptionGrantValidateRPCSubject = "auth.rpc.caption_grant.validate"
	// CaptionGrantRevokeRPCSubject invalidates a completed or cancelled grant.
	CaptionGrantRevokeRPCSubject = "auth.rpc.caption_grant.revoke"
	// #nosec G101 -- NATS subject name, not a credential.
	ValidateAccessTokenRPCSubject = "auth.rpc.token.validate"
	// RevokeSessionRPCSubject invalidates one browser login session.
	RevokeSessionRPCSubject = "auth.rpc.session.revoke"
	// RevokeLoginSessionsRPCSubject is published only by Users Manager.
	RevokeLoginSessionsRPCSubject = "auth.rpc.session.revoke-login"
	// RevokeMatchedSessionsRPCSubject is restricted to Security Automation's
	// NATS identity and revokes only exact account-and-address matches.
	RevokeMatchedSessionsRPCSubject = "auth.rpc.session.revoke-matched"
	// ListSessionsRPCSubject lists active login sessions for administrators.
	ListSessionsRPCSubject      = "auth.rpc.session.list"
	SetLockdownRPCSubject       = "auth.rpc.lockdown.set"
	LockdownChangedEventSubject = "auth.events.lockdown.changed"
)
