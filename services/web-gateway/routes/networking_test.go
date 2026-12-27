package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"lite-nas/services/web-gateway/controllers"
	"lite-nas/services/web-gateway/middlewares"
	"lite-nas/services/web-gateway/modules"
	"lite-nas/services/web-gateway/services"
	webtest "lite-nas/services/web-gateway/testutil"
	"lite-nas/shared/authtoken"
	contract "lite-nas/shared/contracts/networkmanager"
	"lite-nas/shared/testutil/messagingtest"
)

// networkManagementClient captures the manager subject and authenticated operation.
type networkManagementClient struct {
	messagingtest.RecordingClient
	subject string
	request contract.Request
}

// Request records one network management call and returns a completed operation.
func (client *networkManagementClient) Request(_ context.Context, subject string, request, response any) error {
	client.subject = subject
	client.request = request.(contract.Request)
	result := contract.Response{Completed: true}
	if client.request.Kind == "list" {
		result.Output = "inventory"
		if subject == contract.RoutesSubject {
			result.Entries = []contract.InventoryEntry{{Label: "192.0.2.0/24", Route: &contract.Route{Destination: "192.0.2.0/24", Device: "eth0"}}}
		} else {
			result.FirewallStatus = "active"
			result.Entries = []contract.InventoryEntry{{Label: "allow 443/tcp", Rule: &contract.Rule{Action: "allow", Port: 443, Protocol: "tcp"}}}
		}
	}
	*response.(*contract.Response) = result
	return nil
}

// TestNetworkManagementRoutes verifies browser payloads, authorization and RPC dispatch.
func TestNetworkManagementRoutes(t *testing.T) {
	metric := uint32(0)
	for _, tc := range []struct {
		name, role, method, path, body, subject string
		operation                               contract.Operation
		status                                  int
	}{
		{name: "list routes", role: "sudo", method: http.MethodGet, path: "/api/networking/routes", subject: contract.RoutesSubject, operation: contract.Operation{Kind: "list"}, status: http.StatusOK},
		{name: "add a route", role: "sudo", method: http.MethodPost, path: "/api/networking/routes", body: `{"kind":"add","route":{"destination":"192.0.2.0/24","device":"eth0","metric":0}}`, subject: contract.RoutesSubject, operation: contract.Operation{Kind: "add", Route: &contract.Route{Destination: "192.0.2.0/24", Device: "eth0", Metric: &metric}}, status: http.StatusOK},
		{name: "list firewall", role: "sudo", method: http.MethodGet, path: "/api/firewall/rules", subject: contract.FirewallSubject, operation: contract.Operation{Kind: "list"}, status: http.StatusOK},
		{name: "delete a rule", role: "sudo", method: http.MethodPost, path: "/api/firewall/rules", body: `{"kind":"delete","rule":{"action":"allow","source":"192.0.2.0/24","port":443,"protocol":"tcp"}}`, subject: contract.FirewallSubject, operation: contract.Operation{Kind: "delete", Rule: &contract.Rule{Action: "allow", Source: "192.0.2.0/24", Port: 443, Protocol: "tcp"}}, status: http.StatusOK},
		{name: "requires sudo", role: "admin", method: http.MethodGet, path: "/api/networking/routes", status: http.StatusForbidden},
		{name: "rejects invalid action", role: "sudo", method: http.MethodPost, path: "/api/firewall/rules", body: `{"kind":"reset","rule":{"action":"allow","port":443,"protocol":"tcp"}}`, status: http.StatusUnprocessableEntity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &networkManagementClient{}
			handler := NewRouter("gateway", "test", modules.Controllers{NetworkManagement: controllers.NetworkManagementController{Service: services.NewNetworkManagementService(client)}}, middlewares.AuthenticationOptions{
				Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{tc.role}}},
			})
			request := webtest.NewAuthenticatedRequest(tc.method, tc.path, []byte(tc.body))
			recorder := webtest.ServeRequest(handler, request)
			if recorder.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", recorder.Code, tc.status, recorder.Body.String())
			}
			if client.subject != tc.subject {
				t.Fatalf("subject = %q, want %q", client.subject, tc.subject)
			}
			if tc.subject == "" {
				return
			}
			expected := contract.Request{AccessToken: "AT-cookie", Operation: tc.operation}
			if !reflect.DeepEqual(client.request, expected) {
				t.Fatalf("request = %+v, want %+v", client.request, expected)
			}
			var response struct {
				Success bool              `json:"success"`
				Data    contract.Response `json:"data"`
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil || !response.Success || !response.Data.Completed {
				t.Fatalf("unexpected response %s: %v", recorder.Body.String(), err)
			}
			if tc.operation.Kind == "list" && (response.Data.Output != "inventory" || len(response.Data.Entries) != 1) {
				t.Fatalf("missing inventory in %s", recorder.Body.String())
			}
		})
	}
}
