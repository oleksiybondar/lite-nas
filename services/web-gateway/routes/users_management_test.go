package routes

import (
	"context"
	"net/http"
	"testing"

	"lite-nas/services/web-gateway/controllers"
	"lite-nas/services/web-gateway/middlewares"
	"lite-nas/services/web-gateway/modules"
	webtest "lite-nas/services/web-gateway/testutil"
	"lite-nas/shared/authtoken"
	contract "lite-nas/shared/contracts/usersmanager"
)

// usersRouteStub supplies successful account operations to route tests.
type usersRouteStub struct{}

// List returns an empty local account inventory.
func (usersRouteStub) List(context.Context, string) (contract.ListResponse, error) {
	return contract.ListResponse{Users: []contract.User{}, Groups: []contract.Group{}}, nil
}

// Create accepts one valid user request.
func (usersRouteStub) Create(context.Context, contract.CreateRequest) error { return nil }

// Remove accepts one valid removal request.
func (usersRouteStub) Remove(context.Context, contract.RemoveRequest) error { return nil }

// Groups accepts one valid membership request.
func (usersRouteStub) Groups(context.Context, contract.GroupsRequest) error { return nil }

// Password accepts one valid password request.
func (usersRouteStub) Password(context.Context, contract.PasswordRequest) error { return nil }

// TestUsersRoutesChecksRoleAndBody validates the management HTTP boundary.
func TestUsersRoutesChecksRoleAndBody(t *testing.T) {
	for _, testCase := range []struct {
		name, role, method, path, body string
		status                         int
	}{
		{"admin list", "admin", http.MethodGet, "/api/users", "", 200},
		{"security list", "lite-nas-security", http.MethodGet, "/api/users", "", 200},
		{"operator denied", "lite-nas-operator", http.MethodGet, "/api/users", "", 403},
		{"admin create", "sudo", http.MethodPost, "/api/users", `{"name":"alice","preset":"user","password":"StrongPass1!"}`, 200},
		{"security create", "lite-nas-security", http.MethodPost, "/api/users", `{"name":"alice","preset":"admin","password":"StrongPass1!"}`, 200},
		{"option shaped name", "sudo", http.MethodPost, "/api/users", `{"name":"--root","preset":"user","password":"StrongPass1!"}`, 422},
		{"root rejected", "sudo", http.MethodPost, "/api/users", `{"name":"root","preset":"user","password":"StrongPass1!"}`, 422},
		{"security changes groups", "lite-nas-security", http.MethodPut, "/api/users/alice/groups", `{"groups":["sudo"]}`, 200},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			handler := NewRouter("gateway", "test", modules.Controllers{UsersManagement: controllers.NewUsersManagementController(usersRouteStub{})}, middlewares.AuthenticationOptions{Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{testCase.role}}}})
			request := webtest.NewRequest(testCase.method, testCase.path, []byte(testCase.body))
			request.Header.Set("Authorization", "Bearer test-token")
			if got := webtest.ServeRequest(handler, request).Code; got != testCase.status {
				t.Fatalf("status = %d, want %d", got, testCase.status)
			}
		})
	}
}
