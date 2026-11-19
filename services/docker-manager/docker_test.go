package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// roundTripFunc supplies a deterministic Engine API without a Docker daemon.
type roundTripFunc func(*http.Request) (*http.Response, error)

// RoundTrip handles one test request.
func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

// TestDockerClientUsesOnlyUnixSocket verifies that a missing socket fails locally.
// Requirements: docker-manager/IR-001.
func TestDockerClientUsesOnlyUnixSocket(t *testing.T) {
	docker := newDockerClient(t.TempDir() + "/missing.sock")
	var version any
	if err := docker.requestPath(t.Context(), http.MethodGet, "/version", &version); err == nil {
		t.Fatal("missing Unix socket was accepted")
	}
}

// dockerFixture responds to version and inventory calls with a stopped container.
func dockerFixture(t *testing.T, onRequest func(*http.Request), liteNAS ...bool) dockerClient {
	t.Helper()
	containerID := strings.Repeat("a", 64)
	imageID := "sha256:" + strings.Repeat("b", 64)
	labels := ""
	if len(liteNAS) > 0 && liteNAS[0] {
		labels = `,"Labels":{"org.lite-nas.origin":"lite-nas"}`
	}
	return dockerClient{http: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if onRequest != nil {
			onRequest(request)
		}
		body := ""
		switch request.URL.Path {
		case "/version":
			body = `{"ApiVersion":"1.53"}`
		case "/v1.53/containers/json":
			body = `[{"Id":"` + containerID + `","Names":["/example"],"Image":"example:latest","ImageID":"` + imageID + `","State":"exited","Status":"Exited"` + labels + `}]`
		case "/v1.53/images/json":
			body = `[{"Id":"` + imageID + `","RepoTags":["example:latest"],"Size":123` + labels + `}]`
		case "/v1.53/containers/" + containerID + "/start", "/v1.53/containers/" + containerID + "/stop", "/v1.53/containers/" + containerID:
			body = `{}`
		}
		if body == "" {
			t.Errorf("unexpected Docker API path: %s", request.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
}

// TestContainersMarkExplicitLiteNASOrigin verifies inventory provenance from Docker labels.
// Requirements: docker-manager/FR-005.
func TestContainersMarkExplicitLiteNASOrigin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		labelled bool
	}{
		{name: "labelled", labelled: true},
		{name: "unlabelled", labelled: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items, err := dockerFixture(t, nil, tc.labelled).containers(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if items[0].IsLiteNAS != tc.labelled {
				t.Fatalf("is_lite_nas = %t, want %t", items[0].IsLiteNAS, tc.labelled)
			}
		})
	}
}

// TestImagesMarkExplicitLiteNASOrigin verifies image provenance from Docker labels.
// Requirements: docker-manager/FR-005.
func TestImagesMarkExplicitLiteNASOrigin(t *testing.T) {
	for _, tc := range []struct {
		name     string
		labelled bool
	}{
		{name: "labelled", labelled: true},
		{name: "unlabelled", labelled: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items, err := dockerFixture(t, nil, tc.labelled).images(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if items[0].IsLiteNAS != tc.labelled {
				t.Fatalf("is_lite_nas = %t, want %t", items[0].IsLiteNAS, tc.labelled)
			}
		})
	}
}

// TestContainersIncludesStopped verifies that the all flag includes stopped containers.
// Requirements: docker-manager/FR-001.
func TestContainersIncludesStopped(t *testing.T) {
	docker := dockerFixture(t, func(request *http.Request) {
		if request.URL.Path == "/v1.53/containers/json" && request.URL.Query().Get("all") != "1" {
			t.Error("missing all flag")
		}
	})
	items, err := docker.containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].State != "exited" {
		t.Fatalf("stopped container missing: %#v", items)
	}
}

// TestImagesMarksStoppedContainerImageInUse verifies that a stopped container protects its image.
// Requirements: docker-manager/FR-002.
func TestImagesMarksStoppedContainerImageInUse(t *testing.T) {
	docker := dockerFixture(t, func(request *http.Request) {
		if request.URL.Path == "/v1.53/images/json" && request.URL.Query().Get("all") != "1" {
			t.Error("missing all flag")
		}
	})
	items, err := docker.images(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || !items[0].InUse {
		t.Fatalf("used image not marked: %#v", items)
	}
}

// TestDeleteImageRejectsStoppedContainerImage verifies the preflight use check.
// Requirements: docker-manager/FR-004.
func TestDeleteImageRejectsStoppedContainerImage(t *testing.T) {
	imageID := "sha256:" + strings.Repeat("b", 64)
	docker := dockerFixture(t, nil)
	if err := docker.action(context.Background(), "delete-image", imageID); err == nil {
		t.Fatal("deleted image referenced by stopped container")
	}
}

// TestActionRejectsOptionShapedID verifies that input never becomes a Docker path or option.
// Requirements: docker-manager/SR-002.
func TestActionRejectsOptionShapedID(t *testing.T) {
	docker := dockerFixture(t, nil)
	if err := docker.action(context.Background(), "remove", "--force"); err == nil {
		t.Fatal("accepted option-shaped ID")
	}
}

// TestContainerActionsUseFullIDs checks each supported non-force container operation.
// Requirements: docker-manager/FR-003.
func TestContainerActionsUseFullIDs(t *testing.T) {
	id := strings.Repeat("a", 64)
	for _, action := range []string{"start", "stop", "remove"} {
		t.Run(action, func(t *testing.T) {
			docker := dockerFixture(t, nil)
			if err := docker.action(context.Background(), action, id); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestDeleteUnusedImageUsesNonForceAPI checks the actual unused-image path.
// Requirements: docker-manager/FR-004.
func TestDeleteUnusedImageUsesNonForceAPI(t *testing.T) {
	id := "sha256:" + strings.Repeat("b", 64)
	forced := false
	docker := dockerClient{http: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		body := `{}`
		if request.URL.Path == "/version" {
			body = `{"ApiVersion":"1.53"}`
		}
		if request.URL.Path == "/v1.53/containers/json" {
			body = `[]`
		}
		if request.Method == http.MethodDelete {
			forced = request.URL.Query().Get("force") != "0"
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	if err := docker.action(context.Background(), "delete-image", id); err != nil || forced {
		t.Fatalf("image delete = %v, force = %t", err, forced)
	}
}
