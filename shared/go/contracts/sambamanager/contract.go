// Package sambamanager defines the authenticated RPC boundary for managing SMB shares.
package sambamanager

const (
	ListSubject           = "samba-manager.rpc.list"
	CreateShareSubject    = "samba-manager.rpc.share.create"
	EnrollUserSubject     = "samba-manager.rpc.user.enroll"
	ChangePasswordSubject = "samba-manager.rpc.user.password"
)

// ListRequest authorizes inspection of managed shares and Samba accounts.
type ListRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

// Share describes a managed SMB share with either guest access or an explicit Unix user allowlist.
type Share struct {
	Name     string   `json:"name" validate:"required,max=80"`
	Path     string   `json:"path" validate:"required,max=4096"`
	ReadOnly bool     `json:"read_only"`
	Guest    bool     `json:"guest,omitempty"`
	Users    []string `json:"users" validate:"max=128,unique,dive,required,max=32"`
}

// ListResponse reports the managed shares, enrolled accounts, and configured share roots.
type ListResponse struct {
	Shares        []Share  `json:"shares"`
	Users         []string `json:"users"`
	Roots         []string `json:"roots"`
	HostRoot      string   `json:"host_root,omitempty"`
	SourceBrowser bool     `json:"source_browser,omitempty"`
}

// CreateShareRequest requests a new share whose resolved path must lie under an approved root.
type CreateShareRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Share       Share  `json:"share"`
}

// EnrollUserRequest sets an SMB credential for an existing regular Unix account.
// Password is input only and must be kept out of response bodies and logs.
type EnrollUserRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Name        string `json:"name" validate:"required,max=32"`
	Password    string `json:"password" validate:"required,max=256"`
}

// ChangePasswordRequest changes an enrolled account's SMB password.
type ChangePasswordRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Name        string `json:"name" validate:"required,max=32"`
	Password    string `json:"password" validate:"required,max=256"`
}

// ActionResponse confirms that the requested change took effect.
type ActionResponse struct {
	Completed          bool `json:"completed"`
	InvalidDirectory   bool `json:"invalid_directory,omitempty"`
	ProtectedDirectory bool `json:"protected_directory,omitempty"`
}
