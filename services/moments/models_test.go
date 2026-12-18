package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"lite-nas/shared/browserauth"
	"lite-nas/shared/roleauth"
)

// modelTestClient records model RPC requests and supplies ready worker responses.
type modelTestClient struct {
	subjects       []string
	unloadError    error
	unloadRejected bool
}

func (client *modelTestClient) Publish(context.Context, string, any) error { return nil }

func (client *modelTestClient) Request(_ context.Context, subject string, _ any, response any) error {
	client.subjects = append(client.subjects, subject)
	if strings.HasSuffix(subject, ".rpc.unload") {
		if client.unloadError != nil {
			return client.unloadError
		}
		if client.unloadRejected {
			return json.Unmarshal([]byte(`{"unloaded":false}`), response)
		}
		return json.Unmarshal([]byte(`{"unloaded":true}`), response)
	}
	switch subject {
	case "moments.captions.rpc.reload", "moments.captions.rpc.status":
		return json.Unmarshal([]byte(`{"ready":true,"configured":true,"processes":1}`), response)
	default:
		return errors.New("unexpected model subject")
	}
}

// mustUnloadModel invokes an expected-successful unload through the production adapter.
func mustUnloadModel(t *testing.T, places *cityIndex, id string) {
	t.Helper()
	if err := places.unloadModel(t.Context(), id); err != nil {
		t.Fatal(err)
	}
}

func TestModelUnloadRoutesEveryWorker(t *testing.T) {
	for _, test := range []struct{ id, worker string }{
		{"caption", "captions"}, {"embedding", "vectors"}, {"translate", "translate"},
	} {
		t.Run(test.id, func(t *testing.T) {
			client := &modelTestClient{}
			mustUnloadModel(t, &cityIndex{messaging: client}, test.id)
			if strings.Join(client.subjects, ",") != "moments."+test.worker+".rpc.unload" {
				t.Fatalf("unload RPCs = %v", client.subjects)
			}
		})
	}
}

func TestModelUnloadRequiresAcknowledgment(t *testing.T) {
	client := &modelTestClient{unloadRejected: true}
	if err := (&cityIndex{messaging: client}).unloadModel(t.Context(), "caption"); err == nil {
		t.Fatal("accepted negative acknowledgment")
	}
}

func TestModelUnloadHTTPAcceptsEveryModel(t *testing.T) {
	for _, id := range []string{"caption", "embedding", "translate"} {
		t.Run(id, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/api/ai-models/"+id+"/unload", strings.NewReader("{}"))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			modelTestRouter(&modelTestClient{}).ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				t.Fatalf("unload status = %d, body = %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestModelUnloadRequiresAdministrator(t *testing.T) {
	auth := authStub{session: browserauth.Session{UserID: "alice", Roles: []string{"user"}}}
	router := newRouterWithRuntime(auth, "", nil, fileServiceClient{}, "", "/home", nil, &cityIndex{messaging: &modelTestClient{}})
	request := httptest.NewRequest(http.MethodPost, "/api/ai-models/caption/unload", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("unload status = %d, want forbidden", response.Code)
	}
}

func TestModelUnloadRejectsUnknownModel(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/ai-models/unknown/unload", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	modelTestRouter(&modelTestClient{}).ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unload status = %d, want unprocessable", response.Code)
	}
}

func (client *modelTestClient) Drain() error { return nil }
func (client *modelTestClient) Close()       {}

// modelTestRouter mounts the model API with an administrator and a ready caption worker.
func modelTestRouter(client *modelTestClient) http.Handler {
	auth := authStub{session: browserauth.Session{UserID: "admin", Roles: []string{roleauth.RoleAdmin}}}
	places := &cityIndex{captionScript: "caption", messaging: client}
	return newRouterWithRuntime(auth, "", nil, fileServiceClient{}, "", "/home", nil, places)
}

// TestCaptionModelStatusID verifies the model listing uses the current identifier.
func TestCaptionModelStatusID(t *testing.T) {
	response := httptest.NewRecorder()
	modelTestRouter(&modelTestClient{}).ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/ai-models", nil))
	var body struct {
		Models []aiModelStatus `json:"models"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Models) == 0 || body.Models[0].ID != "caption" {
		t.Fatalf("model statuses = %+v", body.Models)
	}
}

// TestLocalCaptionModelStatusID verifies the in-process worker uses the same identifier.
func TestLocalCaptionModelStatusID(t *testing.T) {
	status := (&cityIndex{}).captionStatus()
	if status.ID != "caption" {
		t.Fatalf("local caption model ID = %q", status.ID)
	}
}

// TestLocalCaptionReloadDispatch verifies the identifier selects the caption worker.
func TestLocalCaptionReloadDispatch(t *testing.T) {
	_, err := (&cityIndex{}).reloadModel(context.Background(), "caption")
	if err == nil || err.Error() != "caption worker is disabled" {
		t.Fatalf("local caption reload error = %v", err)
	}
}

// TestCaptionModelReload routes the new identifier to the caption worker.
func TestCaptionModelReload(t *testing.T) {
	client := &modelTestClient{}
	request := httptest.NewRequest(http.MethodPost, "/api/ai-models/caption/reload", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	modelTestRouter(client).ServeHTTP(response, request)
	if response.Code != http.StatusOK || strings.Join(client.subjects, ",") != "moments.captions.rpc.reload,moments.captions.rpc.status" {
		t.Fatalf("reload status = %d, subjects = %v, body = %s", response.Code, client.subjects, response.Body.String())
	}
}

// TestLegacyCaptionModelIDRejected verifies the obsolete API identifier is invalid.
func TestLegacyCaptionModelIDRejected(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/ai-models/blip/reload", strings.NewReader("{}"))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	modelTestRouter(&modelTestClient{}).ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("legacy reload status = %d, body = %s", response.Code, response.Body.String())
	}
}
