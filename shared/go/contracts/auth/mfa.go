package auth

// MFARPCSubject manages the authenticated caller's host OTP enrollment.
const MFARPCSubject = "auth.rpc.mfa"

// MFAInput describes a self-service enrollment or removal operation.
type MFAInput struct {
	Action   string `json:"action" validate:"required,oneof=status start confirm disable"`
	Password string `json:"password,omitempty" validate:"max=4096"`
	Code     string `json:"code,omitempty" validate:"omitempty,len=6,number"`
}

// MFARequest identifies a session and its requested OTP operation.
type MFARequest struct {
	AccessToken string   `json:"access_token" validate:"required,max=8192"`
	Input       MFAInput `json:"input" validate:"required"`
}

// MFAResponse reports enrollment state. Only starting setup returns the provisioning key.
type MFAResponse struct {
	Status  Status `json:"status"`
	Enabled bool   `json:"enabled"`
	Key     string `json:"key,omitempty"`
}
