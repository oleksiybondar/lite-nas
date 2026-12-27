// Package nfsmanager defines the authenticated RPC boundary for managing NFSv4 exports.
package nfsmanager

const (
	ListSubject         = "nfs-manager.rpc.list"
	CreateExportSubject = "nfs-manager.rpc.export.create"
)

// ListRequest authorizes inspection of managed exports.
type ListRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

// Export describes a managed NFSv4 export. Existing Unix UID/GID permissions
// determine file access, with root squashing enforced by the server. An empty
// client list allows any client that can reach the server.
type Export struct {
	Path     string   `json:"path" validate:"required,max=4096"`
	Pseudo   string   `json:"pseudo" validate:"required,max=4096"`
	ReadOnly bool     `json:"read_only"`
	Clients  []string `json:"clients" validate:"max=128,unique,dive,required,max=64"`
}

// ListResponse reports the managed exports and configured export roots.
type ListResponse struct {
	Exports       []Export `json:"exports"`
	Roots         []string `json:"roots"`
	HostRoot      string   `json:"host_root,omitempty"`
	SourceBrowser bool     `json:"source_browser,omitempty"`
}

// CreateExportRequest requests an NFSv4 export under an approved root.
// When specified, clients must be explicit IP addresses or CIDR prefixes.
type CreateExportRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Export      Export `json:"export"`
}

// ActionResponse confirms that the named export is active.
type ActionResponse struct {
	Completed          bool `json:"completed"`
	InvalidDirectory   bool `json:"invalid_directory,omitempty"`
	ProtectedDirectory bool `json:"protected_directory,omitempty"`
}
