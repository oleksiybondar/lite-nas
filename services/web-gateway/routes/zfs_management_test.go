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
	contract "lite-nas/shared/contracts/zfsmanager"
)

// zfsRouteStub stands in for the ZFS RPC client in gateway route tests.
type zfsRouteStub struct{}

// List returns one empty inventory.
func (zfsRouteStub) List(context.Context, string) ([]contract.Item, error) {
	return []contract.Item{}, nil
}

// Create records an accepted creation request.
func (zfsRouteStub) Create(context.Context, contract.CreateRequest) error { return nil }

// Delete records an accepted deletion request.
func (zfsRouteStub) Delete(context.Context, contract.DeleteRequest) error { return nil }

// Set records an accepted property request.
func (zfsRouteStub) Set(context.Context, contract.SetRequest) error { return nil }

// TestZFSRoutes checks administrator authorization and HTTP DTO validation.
func TestZFSRoutes(t *testing.T) {
	cases := []struct {
		name, role, method, path, body string
		status                         int
	}{
		{"admin inventory", "admin", http.MethodGet, "/api/zfs/items", "", 200},
		{"sudo inventory", "sudo", http.MethodGet, "/api/zfs/items", "", 200},
		{"operator denied", "lite-nas-operator", http.MethodGet, "/api/zfs/items", "", 403},
		{"admin creation", "admin", http.MethodPost, "/api/zfs/items", `{"kind":"dataset","name":"tank/home"}`, 200},
		{"option shaped name rejected", "admin", http.MethodPost, "/api/zfs/items", `{"kind":"dataset","name":"--force"}`, 422},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			handler := NewRouter("gateway", "test", modules.Controllers{ZFSManagement: controllers.NewZFSManagementController(zfsRouteStub{})}, middlewares.AuthenticationOptions{Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{testCase.role}}}})
			request := webtest.NewRequest(testCase.method, testCase.path, []byte(testCase.body))
			request.Header.Set("Authorization", "Bearer test-token")
			if got := webtest.ServeRequest(handler, request).Code; got != testCase.status {
				t.Fatalf("status = %d, want %d", got, testCase.status)
			}
		})
	}
}
