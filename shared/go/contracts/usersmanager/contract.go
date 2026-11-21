// Package usersmanager defines the authenticated host account management RPC contract.
package usersmanager

const (
	ListSubject     = "users-manager.rpc.list"
	CreateSubject   = "users-manager.rpc.create"
	RemoveSubject   = "users-manager.rpc.remove"
	GroupsSubject   = "users-manager.rpc.groups"
	PasswordSubject = "users-manager.rpc.password"
)

// User is one local host account in the account inventory.
type User struct {
	Name         string   `json:"name"`
	UID          uint32   `json:"uid"`
	GID          uint32   `json:"gid"`
	FullName     string   `json:"full_name"`
	Home         string   `json:"home"`
	Shell        string   `json:"shell"`
	PrimaryGroup string   `json:"primary_group"`
	Groups       []string `json:"groups"`
	System       bool     `json:"system"`
}

// Group is one local host group and its effective local members.
type Group struct {
	Name    string   `json:"name"`
	GID     uint32   `json:"gid"`
	Members []string `json:"members"`
}

// ListRequest authorizes an inventory read.
type ListRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

// ListResponse returns local users and groups from the host account files.
type ListResponse struct {
	Users  []User  `json:"users"`
	Groups []Group `json:"groups"`
}

// CreateRequest creates a regular account with one role preset and password.
type CreateRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Name        string `json:"name" validate:"required,max=32"`
	FullName    string `json:"full_name" validate:"max=128"`
	Preset      string `json:"preset" validate:"required,oneof=user admin security"`
	Password    string `json:"password" validate:"required,min=1,max=4096"`
}

// RemoveRequest identifies one regular local account to remove.
type RemoveRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Name        string `json:"name" validate:"required,max=32"`
}

// GroupsRequest replaces one regular account's supplementary memberships.
type GroupsRequest struct {
	AccessToken string   `json:"access_token" validate:"required,max=8192"`
	Name        string   `json:"name" validate:"required,max=32"`
	Groups      []string `json:"groups" validate:"max=128,dive,required,max=32"`
}

// PasswordRequest changes one regular account's password through host PAM.
type PasswordRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	Name        string `json:"name" validate:"required,max=32"`
	Password    string `json:"password" validate:"required,min=1,max=4096"`
}

// ActionResponse confirms one completed account mutation.
type ActionResponse struct {
	Completed bool `json:"completed"`
}
