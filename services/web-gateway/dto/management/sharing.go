package management

import (
	"lite-nas/services/web-gateway/dto"
	nfs "lite-nas/shared/contracts/nfsmanager"
	samba "lite-nas/shared/contracts/sambamanager"
)

// SambaInventoryData is the browser-facing SMB inventory.
type SambaInventoryData samba.ListResponse

// NFSInventoryData is the browser-facing NFS inventory.
type NFSInventoryData nfs.ListResponse

// SambaInventoryOutput returns the managed SMB configuration.
type SambaInventoryOutput struct {
	Body struct {
		dto.ResponseMeta
		Data SambaInventoryData `json:"data"`
	}
}

// NFSInventoryOutput returns the managed NFS configuration.
type NFSInventoryOutput struct {
	Body struct {
		dto.ResponseMeta
		Data NFSInventoryData `json:"data"`
	}
}

// ShareCreateInput validates a new SMB share at the HTTP boundary.
type ShareCreateInput struct {
	Body struct {
		Name     string   `json:"name" minLength:"1" maxLength:"80"`
		Path     string   `json:"path" minLength:"1" maxLength:"4096"`
		ReadOnly bool     `json:"read_only"`
		Guest    bool     `json:"guest,omitempty"`
		Users    []string `json:"users,omitempty" maxItems:"128"`
	}
}

// SambaEnrollInput validates an existing Unix username and SMB password.
type SambaEnrollInput struct {
	Body struct {
		Name     string `json:"name" minLength:"1" maxLength:"32" pattern:"^[A-Za-z_][A-Za-z0-9_.-]*$"`
		Password string `json:"password" minLength:"1" maxLength:"256"`
	}
}

// SambaPasswordInput identifies the enrolled account and receives its new SMB-only secret.
type SambaPasswordInput struct {
	Name string `path:"name" minLength:"1" maxLength:"32" pattern:"^[A-Za-z_][A-Za-z0-9_.-]*$"`
	Body struct {
		Password string `json:"password" writeOnly:"true"`
	}
}

// ExportCreateInput validates an NFSv4 export at the HTTP boundary.
type ExportCreateInput struct {
	Body struct {
		Path     string   `json:"path" minLength:"1" maxLength:"4096"`
		Pseudo   string   `json:"pseudo" minLength:"1" maxLength:"4096"`
		ReadOnly bool     `json:"read_only"`
		Clients  []string `json:"clients,omitempty" maxItems:"128"`
	}
}

// LegacyNFSImportInput carries caller-provided files for an offline conversion.
type LegacyNFSImportInput struct {
	Body struct {
		Root          string `json:"root,omitempty" maxLength:"4096"`
		BindAddress   string `json:"bind_address,omitempty" maxLength:"64"`
		ExportsFormat string `json:"exports_format" enum:"file,active"`
		Exports       string `json:"exports" minLength:"1" maxLength:"131072"`
		NFSConfig     string `json:"nfs_conf" maxLength:"131072"`
	}
}

// LegacyNFSImportData contains the candidate configuration and its review notes.
type LegacyNFSImportData struct {
	Config string   `json:"config"`
	Notes  []string `json:"notes"`
}

// LegacyNFSImportOutput returns the result of an offline conversion.
type LegacyNFSImportOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         struct {
		dto.ResponseMeta
		Data LegacyNFSImportData `json:"data"`
	}
}
