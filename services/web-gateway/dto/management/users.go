package management

import (
	"time"

	"lite-nas/services/web-gateway/dto"
	contract "lite-nas/shared/contracts/usersmanager"
)

// UsersListOutput wraps local host accounts and groups in gateway metadata.
type UsersListOutput struct{ Body UsersListBody }

// UsersListBody is the validated account inventory response.
type UsersListBody struct {
	dto.ResponseMeta
	Data contract.ListResponse `json:"data"`
}

// NewUsersListBody constructs a successful inventory response.
func NewUsersListBody(inventory contract.ListResponse) UsersListBody {
	return UsersListBody{ResponseMeta: dto.ResponseMeta{Success: true, Timestamp: time.Now()}, Data: inventory}
}

// UserCreateInput validates account creation at the HTTP boundary.
type UserCreateInput struct{ Body UserCreateBody }

// UserCreateBody contains the regular account preset and initial password.
type UserCreateBody struct {
	Name     string `json:"name" minLength:"1" maxLength:"32" pattern:"^[A-Za-z_][A-Za-z0-9_.-]*$"`
	FullName string `json:"full_name,omitempty" maxLength:"128" pattern:"^[^:\\r\\n]*$"`
	Preset   string `json:"preset" enum:"user,admin,security"`
	Password string `json:"password" minLength:"1" maxLength:"4096"`
}

// UserRemoveInput identifies one local regular account.
type UserRemoveInput struct {
	Name string `path:"name" minLength:"1" maxLength:"32" pattern:"^[A-Za-z_][A-Za-z0-9_.-]*$"`
}

// UserGroupsInput validates a supplementary group replacement.
type UserGroupsInput struct {
	Name string `path:"name" minLength:"1" maxLength:"32" pattern:"^[A-Za-z_][A-Za-z0-9_.-]*$"`
	Body UserGroupsBody
}

// UserGroupsBody lists existing group names to retain for the account.
type UserGroupsBody struct {
	Groups []string `json:"groups" maxItems:"128"`
}

// UserPasswordInput validates an administrative password change.
type UserPasswordInput struct {
	Name string `path:"name" minLength:"1" maxLength:"32" pattern:"^[A-Za-z_][A-Za-z0-9_.-]*$"`
	Body UserPasswordBody
}

// UserPasswordBody holds the secret sent directly to PAM by Users Manager.
type UserPasswordBody struct {
	Password string `json:"password" minLength:"1" maxLength:"4096"`
}
