package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"lite-nas/services/web-gateway/controllers"
	"lite-nas/services/web-gateway/middlewares"
	"lite-nas/services/web-gateway/modules"
	"lite-nas/services/web-gateway/services"
	webtest "lite-nas/services/web-gateway/testutil"
	"lite-nas/shared/authtoken"
	"lite-nas/shared/contracts/nfsmanager"
	"lite-nas/shared/contracts/sambamanager"
	"lite-nas/shared/testutil/messagingtest"
)

// TestSharingManagementRejectsOperator verifies the role gate before a manager can receive a request.
func TestSharingManagementRejectsOperator(t *testing.T) {
	handler := NewRouter("gateway", "test", modules.Controllers{}, middlewares.AuthenticationOptions{
		Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{"lite-nas-operator"}}},
	})
	for _, endpoint := range []struct{ method, path string }{
		{http.MethodPost, "/api/sharing/cifs/shares"},
		{http.MethodPost, "/api/sharing/cifs/users"},
		{http.MethodGet, "/api/sharing/nfs"},
		{http.MethodPost, "/api/sharing/nfs/exports"},
		{http.MethodPost, "/api/sharing/nfs/import"},
	} {
		t.Run(endpoint.method+" "+endpoint.path, func(t *testing.T) {
			request := webtest.NewRequest(endpoint.method, endpoint.path, []byte(`{}`))
			request.Header.Set("Authorization", "Bearer test-token")
			if got := webtest.ServeRequest(handler, request).Code; got != http.StatusForbidden {
				t.Fatalf("status = %d, want %d", got, http.StatusForbidden)
			}
		})
	}
}

// nfsCreateClient completes the export operation forwarded to its manager.
type nfsCreateClient struct {
	messagingtest.RecordingClient
	invalidDirectory bool
}

// Request returns the manager response for create-export requests.
func (c *nfsCreateClient) Request(_ context.Context, _ string, _ any, response any) error {
	*response.(*nfsmanager.ActionResponse) = nfsmanager.ActionResponse{Completed: !c.invalidDirectory, InvalidDirectory: c.invalidDirectory}
	return nil
}

// TestNFSExportAllowsOmittedClients verifies that the HTTP boundary accepts an unrestricted export.
func TestNFSExportAllowsOmittedClients(t *testing.T) {
	handler := NewRouter("gateway", "test", modules.Controllers{
		Sharing: controllers.SharingController{Service: services.NewSharingManagementService(&nfsCreateClient{})},
	}, middlewares.AuthenticationOptions{
		Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{"admin"}}},
	})
	request := webtest.NewAuthenticatedRequest(http.MethodPost, "/api/sharing/nfs/exports", []byte(`{"path":"/shares/photos","pseudo":"/photos","read_only":false}`))
	if got := webtest.ServeRequest(handler, request).Code; got != http.StatusOK {
		t.Fatalf("status = %d, want %d", got, http.StatusOK)
	}
}

// TestNFSExportReportsInvalidDirectory verifies the UI receives a field-specific validation error.
func TestNFSExportReportsInvalidDirectory(t *testing.T) {
	handler := NewRouter("gateway", "test", modules.Controllers{
		Sharing: controllers.SharingController{Service: services.NewSharingManagementService(&nfsCreateClient{invalidDirectory: true})},
	}, middlewares.AuthenticationOptions{
		Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{"admin"}}},
	})
	request := webtest.NewAuthenticatedRequest(http.MethodPost, "/api/sharing/nfs/exports", []byte(`{"path":"/shares/missing","pseudo":"/media","read_only":false}`))
	response := webtest.ServeRequest(handler, request)
	if response.Code != http.StatusUnprocessableEntity || !bytes.Contains(response.Body.Bytes(), []byte(`"location":"body.path"`)) {
		t.Fatalf("expected 422 with a directory field error, got %d: %s", response.Code, response.Body)
	}
}

// sambaDirectoryErrorClient simulates the Samba manager rejecting a share directory.
type sambaDirectoryErrorClient struct {
	messagingtest.RecordingClient
}

// Request returns a typed directory validation failure.
func (*sambaDirectoryErrorClient) Request(_ context.Context, _ string, _ any, response any) error {
	*response.(*sambamanager.ActionResponse) = sambamanager.ActionResponse{InvalidDirectory: true}
	return nil
}

// TestSMBShareReportsInvalidDirectory verifies the browser receives a path-specific error.
func TestSMBShareReportsInvalidDirectory(t *testing.T) {
	handler := NewRouter("gateway", "test", modules.Controllers{
		Sharing: controllers.SharingController{Service: services.NewSharingManagementService(&sambaDirectoryErrorClient{})},
	}, middlewares.AuthenticationOptions{
		Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{"admin"}}},
	})
	request := webtest.NewAuthenticatedRequest(http.MethodPost, "/api/sharing/cifs/shares", []byte(`{"name":"media","path":"/shares/missing","read_only":false,"users":["alice"]}`))
	response := webtest.ServeRequest(handler, request)
	if response.Code != http.StatusUnprocessableEntity || !bytes.Contains(response.Body.Bytes(), []byte(`"location":"body.path"`)) {
		t.Fatalf("expected 422 with a directory field error, got %d: %s", response.Code, response.Body)
	}
}

// sambaPasswordClient records the destination account without storing the password.
type sambaPasswordClient struct {
	messagingtest.RecordingClient
	target string
}

// Request confirms delivery of the SMB password command.
func (c *sambaPasswordClient) Request(_ context.Context, subject string, request any, response any) error {
	if subject == sambamanager.ChangePasswordSubject {
		c.target = request.(sambamanager.ChangePasswordRequest).Name
		response.(*sambamanager.ActionResponse).Completed = true
	}
	return nil
}

// TestSMBPasswordAuthorization checks ownership and administrator reset permission.
func TestSMBPasswordAuthorization(t *testing.T) {
	for _, test := range []struct {
		name, target string
		roles        []string
		status       int
	}{
		{"self", "alice", []string{"user"}, http.StatusOK},
		{"other", "bob", []string{"user"}, http.StatusForbidden},
		{"admin", "bob", []string{"admin"}, http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := &sambaPasswordClient{}
			handler := NewRouter("gateway", "test", modules.Controllers{
				Sharing: controllers.SharingController{Service: services.NewSharingManagementService(client)},
			}, middlewares.AuthenticationOptions{
				Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Login: "alice", Roles: test.roles}},
			})
			request := webtest.NewAuthenticatedRequest(http.MethodPut, "/api/sharing/cifs/users/"+test.target+"/password", []byte(`{"password":"fixture-password"}`))
			if got := webtest.ServeRequest(handler, request).Code; got != test.status {
				t.Fatalf("status = %d, want %d", got, test.status)
			}
			if test.status == http.StatusOK && client.target != test.target ||
				test.status == http.StatusForbidden && client.target != "" {
				t.Fatalf("unexpected manager request target %q", client.target)
			}
		})
	}
}

// TestLegacyNFSImport verifies an administrator can preview a generated configuration without a manager connection.
func TestLegacyNFSImport(t *testing.T) {
	handler := NewRouter("gateway", "test", modules.Controllers{}, middlewares.AuthenticationOptions{
		Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{"admin"}}},
	})
	payload, err := json.Marshal(map[string]string{
		"exports_format": "file",
		"exports":        "/LiteNAS 192.168.0.0/16(rw,fsid=0)\n/LiteNAS/photos 192.168.0.0/16(rw)\n",
		"nfs_conf":       "[nfsd]\nhost=192.168.1.10\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	request := webtest.NewAuthenticatedRequest(http.MethodPost, "/api/sharing/nfs/import", payload)
	response := webtest.ServeRequest(handler, request)
	var result struct {
		Data struct{ Config string }
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil {
		t.Fatalf("expected migration candidate, got %d: %s", response.Code, response.Body)
	}
	if !bytes.Contains([]byte(result.Data.Config), []byte(`Pseudo = "/photos";`)) ||
		response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected a noncacheable Ganesha preview containing /photos")
	}
}
