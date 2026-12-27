package routes

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"lite-nas/services/web-gateway/controllers"
	"lite-nas/services/web-gateway/middlewares"
	"lite-nas/services/web-gateway/modules"
	webtest "lite-nas/services/web-gateway/testutil"
	"lite-nas/shared/authtoken"
	contract "lite-nas/shared/contracts/dockermanager"
)

// dockerRouteStub records calls after HTTP role and path validation.
type dockerRouteStub struct{ calls int }

// Containers returns one fixture container.
func (s *dockerRouteStub) Containers(context.Context, string) ([]contract.Container, error) {
	s.calls++
	return []contract.Container{}, nil
}

// Images returns an empty fixture inventory.
func (s *dockerRouteStub) Images(context.Context, string) ([]contract.Image, error) {
	s.calls++
	return []contract.Image{}, nil
}

// Networks returns an empty fixture inventory.
func (s *dockerRouteStub) Networks(context.Context, string) (contract.NetworksResponse, error) {
	s.calls++
	return contract.NetworksResponse{Networks: []contract.Network{}}, nil
}

// Action records one validated Docker operation.
func (s *dockerRouteStub) Action(context.Context, string, string, string) error {
	s.calls++
	return nil
}

// Prune records one authorized Docker cleanup request.
func (s *dockerRouteStub) Prune(context.Context, string, string) error {
	s.calls++
	return nil
}

// Create records one validated container creation request.
func (s *dockerRouteStub) Create(context.Context, contract.CreateRequest) error {
	s.calls++
	return nil
}

// TestDockerRoutes checks both role authorization and full-ID path validation.
// Requirements: docker-manager/SR-001, docker-manager/SR-002.
func TestDockerRoutes(t *testing.T) {
	fullID := strings.Repeat("a", 64)
	cases := []struct {
		name, role, method, path string
		status                   int
	}{
		{"docker member inventory", "docker", http.MethodGet, "/api/docker/containers", 200},
		{"sudo member images", "sudo", http.MethodGet, "/api/docker/images", 200},
		{"admin alone denied", "admin", http.MethodGet, "/api/docker/containers", 403},
		{"operator denied", "lite-nas-operator", http.MethodGet, "/api/docker/images", 403},
		{"valid container start", "docker", http.MethodPost, "/api/docker/containers/" + fullID + "/start", 200},
		{"short container ID rejected", "docker", http.MethodPost, "/api/docker/containers/abc/start", 422},
		{"option-shaped ID rejected", "sudo", http.MethodDelete, "/api/docker/containers/--force", 422},
		{"valid image deletion", "sudo", http.MethodDelete, "/api/docker/images/sha256:" + fullID, 200},
		{"container cleanup", "docker", http.MethodPost, "/api/docker/containers/prune", 200},
		{"image cleanup", "sudo", http.MethodPost, "/api/docker/images/prune", 200},
		{"docker member networks", "docker", http.MethodGet, "/api/docker/networks", 200},
		{"network cleanup", "sudo", http.MethodPost, "/api/docker/networks/prune", 200},
		{"operator denied network cleanup", "lite-nas-operator", http.MethodPost, "/api/docker/networks/prune", 403},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &dockerRouteStub{}
			handler := NewRouter("gateway", "test", modules.Controllers{DockerManagement: controllers.NewDockerManagementController(stub)}, middlewares.AuthenticationOptions{Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{tc.role}}}})
			request := webtest.NewRequest(tc.method, tc.path, nil)
			request.Header.Set("Authorization", "Bearer test-token")
			if got := webtest.ServeRequest(handler, request).Code; got != tc.status {
				t.Fatalf("status = %d, want %d", got, tc.status)
			}
		})
	}
}

// TestDockerCreateRouteAcceptsValidSettings verifies the HTTP create boundary.
// Requirements: docker-manager/FR-008.
func TestDockerCreateRouteAcceptsValidSettings(t *testing.T) {
	for _, name := range []string{"", "example"} {
		t.Run(name, func(t *testing.T) {
			stub := &dockerRouteStub{}
			handler := NewRouter("gateway", "test", modules.Controllers{DockerManagement: controllers.NewDockerManagementController(stub)}, middlewares.AuthenticationOptions{Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{"docker"}}}})
			body := `{"image":"example/image:latest","name":"` + name + `","command":[],"environment":[],"ports":[],"mounts":[],"restart_policy":"no","interactive":false}`
			request := webtest.NewRequest(http.MethodPost, "/api/docker/containers", []byte(body))
			request.Header.Set("Authorization", "Bearer test-token")
			if got := webtest.ServeRequest(handler, request).Code; got != http.StatusOK {
				t.Fatalf("status = %d, want 200", got)
			}
		})
	}
}

// TestDockerCreateRouteRejectsInvalidPort verifies Huma validates nested create settings.
// Requirements: docker-manager/FR-008.
func TestDockerCreateRouteRejectsInvalidPort(t *testing.T) {
	stub := &dockerRouteStub{}
	handler := NewRouter("gateway", "test", modules.Controllers{DockerManagement: controllers.NewDockerManagementController(stub)}, middlewares.AuthenticationOptions{Verifier: routeAuthVerifier{claims: authtoken.AccessClaims{Roles: []string{"docker"}}}})
	body := []byte(`{"image":"example/image:latest","ports":[{"host":0,"container":80,"protocol":"tcp"}],"restart_policy":"no"}`)
	request := webtest.NewRequest(http.MethodPost, "/api/docker/containers", body)
	request.Header.Set("Authorization", "Bearer test-token")
	if got := webtest.ServeRequest(handler, request).Code; got != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", got)
	}
}
