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
	contract "lite-nas/shared/contracts/moments"
	services "lite-nas/shared/contracts/servicesmanager"
	"lite-nas/shared/logger"
	"lite-nas/shared/messaging"
	"lite-nas/shared/testutil/authtokentest"
	"lite-nas/shared/testutil/messagingtest"
)

type settingsTestClient struct {
	messagingtest.RecordingClient
	action       contract.AuxiliaryServiceRequest
	actions      []contract.AuxiliaryServiceRequest
	offloads     map[string]bool
	offloadError error
	cleanupCalls int
	actionError  error
	failAction   string
}

func (client *settingsTestClient) Request(ctx context.Context, subject string, request, response any) error {
	if strings.HasSuffix(subject, ".rpc.offload") {
		if client.offloadError != nil {
			return client.offloadError
		}
		policy := request.(contract.ModelOffloadPolicy)
		if client.offloads == nil {
			client.offloads = make(map[string]bool)
		}
		client.offloads[subject] = policy.Enabled
		data, err := json.Marshal(policy)
		if err != nil {
			return err
		}
		return json.Unmarshal(data, response)
	}
	if subject == contract.AIMetadataCleanupRPCSubject {
		client.cleanupCalls++
		data, err := json.Marshal(contract.AIMetadataCleanupResponse{Deleted: 3})
		if err != nil {
			return err
		}
		return json.Unmarshal(data, response)
	}
	if subject != contract.AuxiliaryServiceRPCSubject {
		return client.RecordingClient.Request(ctx, subject, request, response)
	}
	client.action = request.(contract.AuxiliaryServiceRequest)
	client.actions = append(client.actions, client.action)
	if client.actionError != nil && (client.failAction == "" || client.action.Action == client.failAction) {
		return client.actionError
	}
	response.(*services.ActionResponse).Completed = true
	return nil
}

func mustSettingsRouter(t *testing.T, roles []string) (http.Handler, *applicationSettings, *settingsTestClient, string) {
	t.Helper()
	store, _ := mustSearchFixture(t)
	verifier, token := authtokentest.MustIssueAccessToken(t, roles)
	client := &settingsTestClient{RecordingClient: messagingtest.RecordingClient{AuthUsername: "tester"}}
	settings, err := newApplicationSettings(t.Context(), store.db, client, verifier, logger.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	auth := authStub{session: browserauth.Session{UserID: "alice", Roles: roles}}
	scans := newScanManager(store, auth, fileServiceClient{}, &cityIndex{settings: settings})
	return newRouterWithScanManager(auth, "", store, fileServiceClient{}, "", "", nil, scans), settings, client, token
}

func TestSettingsDefaultModes(t *testing.T) {
	_, settings, _, _ := mustSettingsRouter(t, []string{"admin"})
	values, err := settings.list(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{"ai.captions": "disabled", "ai.vectors": "disabled", "ai.translate": "disabled", contract.MediaProcessorSetting: "disabled", contract.ModelOffloadSetting: "true", contract.SingleBackgroundModelSetting: "true"}
	for _, setting := range values {
		if setting.Value == expected[setting.Name] {
			delete(expected, setting.Name)
		}
	}
	if len(expected) != 0 {
		t.Fatalf("missing default settings: %v", expected)
	}
}

// mustUpdateOffload applies a policy in the existing settings fixture.
func mustUpdateOffload(t *testing.T, settings *applicationSettings, value string) contract.Setting {
	t.Helper()
	item, err := settings.update(t.Context(), contract.SettingsUpdateRequest{Name: contract.ModelOffloadSetting, Value: value})
	if err != nil {
		t.Fatal(err)
	}
	return item
}

func TestSettingsOffloadPersistsAcrossStartup(t *testing.T) {
	// moments-backend/IR-004: a saved false survives reconstruction and schema migration.
	_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
	mustUpdateOffload(t, settings, "false")
	if err := createSettings(settings.db); err != nil {
		t.Fatal(err)
	}
	restarted, err := newApplicationSettings(t.Context(), settings.db, client, settings.verifier, logger.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	if restarted.offloadPolicy().Enabled {
		t.Fatal("restart lost disabled offload setting")
	}
}

func TestSettingsSingleBackgroundModelPersists(t *testing.T) {
	// moments-backend/IR-005: migrations and API restarts preserve the saved queue policy.
	_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
	if _, err := settings.update(t.Context(), contract.SettingsUpdateRequest{Name: contract.SingleBackgroundModelSetting, Value: "false"}); err != nil {
		t.Fatal(err)
	}
	if err := createSettings(settings.db); err != nil {
		t.Fatal(err)
	}
	restarted, err := newApplicationSettings(t.Context(), settings.db, client, settings.verifier, logger.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	manager := newScanManager(nil, authStub{}, fileServiceClient{}, &cityIndex{settings: restarted})
	if manager.singleBackgroundModel() {
		t.Fatal("restart lost disabled single background model policy")
	}
}

func TestSettingsSingleBackgroundModelDoesNotChangeServiceMode(t *testing.T) {
	_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
	if _, err := settings.update(t.Context(), contract.SettingsUpdateRequest{Name: contract.SingleBackgroundModelSetting, Value: "false"}); err != nil {
		t.Fatal(err)
	}
	if client.action != (contract.AuxiliaryServiceRequest{}) {
		t.Fatalf("queue policy changed service mode: %+v", client.action)
	}
}

func TestSettingsOffloadAppliesToAllEnabledModels(t *testing.T) {
	// moments-backend/IR-004: one global policy reaches every enabled model.
	for _, value := range []string{"false", "true"} {
		t.Run(value, func(t *testing.T) {
			_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
			for _, service := range auxiliarySettings[:3] {
				settings.modes.Store(service.name, "local")
			}
			mustUpdateOffload(t, settings, value)
			expected := map[string]bool{
				"moments.captions.rpc.offload":  value == "true",
				"moments.vectors.rpc.offload":   value == "true",
				"moments.translate.rpc.offload": value == "true",
			}
			actual, err := json.Marshal(client.offloads)
			if err != nil {
				t.Fatal(err)
			}
			want, err := json.Marshal(expected)
			if err != nil {
				t.Fatal(err)
			}
			if string(actual) != string(want) {
				t.Fatalf("offload policies = %s, want %s", actual, want)
			}
		})
	}
}

func TestSettingsOffloadDoesNotStartDisabledModels(t *testing.T) {
	// moments-backend/IR-004: changing policy must not change service enablement.
	_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
	mustUpdateOffload(t, settings, "false")
	if client.action != (contract.AuxiliaryServiceRequest{}) {
		t.Fatalf("offload setting issued service action: %+v", client.action)
	}
}

func TestSettingsOffloadFailureIsRetried(t *testing.T) {
	// moments-backend/IR-004: a failed live delivery retains policy for reconciliation.
	_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
	settings.modes.Store("ai.captions", "local")
	client.offloadError = errors.New("worker unavailable")
	_, err := settings.update(t.Context(), contract.SettingsUpdateRequest{Name: contract.ModelOffloadSetting, Value: "false"})
	if err == nil {
		t.Fatal("expected live delivery failure")
	}
	client.offloadError = nil
	if err := settings.syncOffload(t.Context()); err != nil {
		t.Fatal(err)
	}
	if enabled, exists := client.offloads["moments.captions.rpc.offload"]; !exists || enabled {
		t.Fatal("retry did not apply saved disabled offload policy")
	}
}

func TestSettingsRejectsMismatchedValues(t *testing.T) {
	for _, item := range []contract.SettingsUpdateRequest{
		{Name: "ai.offload", Value: "local"},
		{Name: "ai.offload", Value: "disabled"},
		{Name: "ai.singleBackgroundModel", Value: "local"},
		{Name: "ai.singleBackgroundModel", Value: "disabled"},
		{Name: "ai.captions", Value: "true"},
		{Name: "ai.vectors", Value: "false"},
	} {
		t.Run(item.Name+"-"+item.Value, func(t *testing.T) {
			_, settings, _, _ := mustSettingsRouter(t, []string{"admin"})
			if _, err := settings.update(t.Context(), item); err == nil {
				t.Fatal("accepted value for a different setting type")
			}
		})
	}
}

func TestSettingsOffloadHTTPRequiresAdministrator(t *testing.T) {
	for _, name := range []string{contract.ModelOffloadSetting, contract.SingleBackgroundModelSetting} {
		t.Run(name, func(t *testing.T) {
			router, _, _, token := mustSettingsRouter(t, []string{"user"})
			request := httptest.NewRequest(http.MethodPut, "/api/settings/"+name, strings.NewReader(`{"value":"false"}`))
			request.Header.Set("Authorization", "Bearer "+token)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want forbidden", response.Code)
			}
		})
	}
}

func TestSettingsOffloadHTTPAcceptsBooleanString(t *testing.T) {
	for _, name := range []string{contract.ModelOffloadSetting, contract.SingleBackgroundModelSetting} {
		t.Run(name, func(t *testing.T) {
			router, _, _, token := mustSettingsRouter(t, []string{"admin"})
			request := httptest.NewRequest(http.MethodPut, "/api/settings/"+name, strings.NewReader(`{"value":"false"}`))
			request.Header.Set("Authorization", "Bearer "+token)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
			}
		})
	}
}

func TestSettingsOffloadRPCUpdatesSavedValue(t *testing.T) {
	for _, name := range []string{contract.ModelOffloadSetting, contract.SingleBackgroundModelSetting} {
		t.Run(name, func(t *testing.T) {
			_, settings, _, token := mustSettingsRouter(t, []string{"admin"})
			server := &messagingtest.RecordingServer{}
			if err := settings.registerRPC(server); err != nil {
				t.Fatal(err)
			}
			payload := []byte(`{"access_token":"` + token + `","name":"` + name + `","value":"false"}`)
			if _, err := server.Handlers[contract.SettingsUpdateRPCSubject](t.Context(), messaging.Envelope{Payload: payload}); err != nil {
				t.Fatal(err)
			}
			if value, _ := settings.modes.Load(name); value != "false" {
				t.Fatalf("RPC policy %s = %v, want false", name, value)
			}
		})
	}
}

func TestSettingsWorkerPolicyRPCReportsSavedValue(t *testing.T) {
	_, settings, _, _ := mustSettingsRouter(t, []string{"admin"})
	mustUpdateOffload(t, settings, "false")
	server := &messagingtest.RecordingServer{}
	if err := settings.registerRPC(server); err != nil {
		t.Fatal(err)
	}
	reply, err := server.Handlers[contract.ModelOffloadGetRPCSubject](t.Context(), messaging.Envelope{Payload: []byte("{}")})
	if err != nil {
		t.Fatal(err)
	}
	if reply != (contract.ModelOffloadPolicy{Enabled: false}) {
		t.Fatalf("worker policy = %#v", reply)
	}
}

func TestSettingsUpdateRequiresAdministrator(t *testing.T) {
	router, _, _, token := mustSettingsRouter(t, []string{"user"})
	request := httptest.NewRequest(http.MethodPut, "/api/settings/ai.captions", strings.NewReader(`{"value":"local"}`))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusForbidden)
	}
}

func TestSettingsRPCControlsOnlySelectedModel(t *testing.T) {
	_, settings, client, token := mustSettingsRouter(t, []string{"admin"})
	server := &messagingtest.RecordingServer{}
	if err := settings.registerRPC(server); err != nil {
		t.Fatal(err)
	}
	for mode, action := range map[string]string{"local": "stop", "disabled": "stop"} {
		t.Run(mode, func(t *testing.T) {
			payload := []byte(`{"access_token":"` + token + `","name":"ai.vectors","value":"` + mode + `"}`)
			if _, err := server.Handlers[contract.SettingsUpdateRPCSubject](t.Context(), messaging.Envelope{Payload: payload}); err != nil {
				t.Fatal(err)
			}
			want := contract.AuxiliaryServiceRequest{Unit: "lite-nas-moments-vectors.service", Action: action}
			if client.action != want {
				t.Fatalf("action = %+v, want %+v", client.action, want)
			}
		})
	}
}

func TestSettingsAIStartIsExplicitAndInMemory(t *testing.T) {
	router, settings, client, token := mustSettingsRouter(t, []string{"admin"})
	if _, err := settings.update(t.Context(), contract.SettingsUpdateRequest{Name: "ai.captions", Value: "local"}); err != nil {
		t.Fatal(err)
	}
	if settings.aiStartRequested.Load() {
		t.Fatal("saving an enabled AI setting unexpectedly granted the start permission")
	}
	request := httptest.NewRequest(http.MethodPost, "/api/settings/ai/start", strings.NewReader("{}"))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	var result struct {
		Started []string `json:"started"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Started) != 1 || result.Started[0] != "ai.captions" {
		t.Fatalf("started = %v, want only enabled captions", result.Started)
	}
	if len(client.actions) != 2 || client.actions[0].Action != "stop" || client.actions[1].Action != "start" {
		t.Fatalf("service actions = %+v, want stop before explicit start", client.actions)
	}
	var value string
	if err := settings.db.QueryRow(`SELECT value FROM settings WHERE name='ai.captions'`).Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "local" {
		t.Fatalf("saved AI mode = %q, want local", value)
	}
	restarted, err := newApplicationSettings(t.Context(), settings.db, client, settings.verifier, logger.NewNop())
	if err != nil {
		t.Fatal(err)
	}
	if restarted.aiStartRequested.Load() {
		t.Fatal("AI start permission persisted across service restart")
	}
	if restarted.pending["lite-nas-moments-captions.service"] != "stop" {
		t.Fatal("enabled AI service was not held stopped after restart")
	}
}

func TestSettingsManualAIModelRestartStopsThenStartsEnabledModel(t *testing.T) {
	_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
	if _, err := settings.update(t.Context(), contract.SettingsUpdateRequest{Name: "ai.captions", Value: "local"}); err != nil {
		t.Fatal(err)
	}
	client.actions = nil
	if err := settings.restartAIModel(t.Context(), "caption"); err != nil {
		t.Fatal(err)
	}
	if len(client.actions) != 2 || client.actions[0].Action != "stop" || client.actions[1].Action != "start" {
		t.Fatalf("service actions = %+v, want explicit stop then start", client.actions)
	}
	if !settings.aiStartRequested.Load() {
		t.Fatal("manual service restart did not open the in-memory AI start gate")
	}
}

func TestSettingsManualAIModelRestartFailureDoesNotRetry(t *testing.T) {
	_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
	if _, err := settings.update(t.Context(), contract.SettingsUpdateRequest{Name: "ai.captions", Value: "local"}); err != nil {
		t.Fatal(err)
	}
	client.actions = nil
	client.actionError = errors.New("service manager unavailable")
	client.failAction = "start"
	if err := settings.restartAIModel(t.Context(), "caption"); err == nil {
		t.Fatal("manual restart unexpectedly succeeded")
	}
	if len(client.actions) != 2 || client.actions[0].Action != "stop" || client.actions[1].Action != "start" {
		t.Fatalf("service actions = %+v, want explicit stop then failed start", client.actions)
	}
	if settings.aiStartRequested.Load() {
		t.Fatal("failed manual restart left AI calls enabled")
	}
	if _, exists := settings.pending["lite-nas-moments-captions.service"]; exists {
		t.Fatal("failed manual restart was retained for automatic retry")
	}
}

func TestSettingsExplicitAIStartFailureDoesNotRetryAutomatically(t *testing.T) {
	_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
	if _, err := settings.update(t.Context(), contract.SettingsUpdateRequest{Name: "ai.captions", Value: "local"}); err != nil {
		t.Fatal(err)
	}
	client.actionError = errors.New("service manager unavailable")
	client.failAction = "start"
	if _, err := settings.startAIModels(t.Context()); err == nil {
		t.Fatal("explicit AI start unexpectedly succeeded")
	}
	if _, exists := settings.pending["lite-nas-moments-captions.service"]; exists {
		t.Fatal("failed explicit AI start was retained for automatic retry")
	}
}

func TestAIModelRestartHTTPStartsEnabledServiceManually(t *testing.T) {
	router, settings, client, token := mustSettingsRouter(t, []string{"admin"})
	if _, err := settings.update(t.Context(), contract.SettingsUpdateRequest{Name: "ai.captions", Value: "local"}); err != nil {
		t.Fatal(err)
	}
	client.actions = nil
	request := httptest.NewRequest(http.MethodPost, "/api/ai-models/caption/restart", strings.NewReader("{}"))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body.String())
	}
	if len(client.actions) != 2 || client.actions[0].Action != "stop" || client.actions[1].Action != "start" {
		t.Fatalf("service actions = %+v, want explicit stop then start", client.actions)
	}
}

func TestSettingsMediaProcessorModes(t *testing.T) {
	_, settings, client, token := mustSettingsRouter(t, []string{"admin"})
	server := &messagingtest.RecordingServer{}
	if err := settings.registerRPC(server); err != nil {
		t.Fatal(err)
	}
	for mode, action := range map[string]string{"local": "start", "disabled": "stop"} {
		t.Run(mode, func(t *testing.T) {
			payload := []byte(`{"access_token":"` + token + `","name":"media.processor","value":"` + mode + `"}`)
			if _, err := server.Handlers[contract.SettingsUpdateRPCSubject](t.Context(), messaging.Envelope{Payload: payload}); err != nil {
				t.Fatal(err)
			}
			want := contract.AuxiliaryServiceRequest{Unit: mediaProcessorUnit, Action: action}
			if client.action != want {
				t.Fatalf("action = %+v, want %+v", client.action, want)
			}
		})
	}
}

func TestSettingsRejectsRetiredRemoteMode(t *testing.T) {
	router, _, _, token := mustSettingsRouter(t, []string{"admin"})
	request := httptest.NewRequest(http.MethodPut, "/api/settings/ai.captions", strings.NewReader(`{"value":"remote"}`))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
}

func TestSettingsDisabledProcessorSkipsUploadMetadata(t *testing.T) {
	router, settings, _, _ := mustSettingsRouter(t, []string{"admin"})
	const id = "00000000-0000-4000-8000-000000000001"
	mustSearchRows(t, &galleryStore{db: settings.db}, `INSERT INTO galleries
		(id,type,name,owner_id,visibility,upload_directory,created_at,updated_at)
		VALUES('`+id+`','ALBUM','Holiday','alice','PRIVATE','/home/alice/photos','now','now')`)
	mustGalleryRequest(t, router, http.MethodPost, "/api/galleries/"+id+"/media-metadata", `{"path":"/home/alice/photos/photo.jpg"}`, http.StatusNoContent)
}

func TestSettingsUpgradeDisablesRetiredModeAndRemovesCredentials(t *testing.T) {
	_, settings, _, _ := mustSettingsRouter(t, []string{"admin"})
	if _, err := settings.db.Exec(`UPDATE settings SET value='remote' WHERE name='ai.captions';
		UPDATE settings SET value='local' WHERE name='ai.vectors';
		CREATE TABLE remote_ai_settings (credential BLOB)`); err != nil {
		t.Fatal(err)
	}
	if err := createSettings(settings.db); err != nil {
		t.Fatal(err)
	}
	var captions, vectors string
	err := settings.db.QueryRow(`SELECT
		(SELECT value FROM settings WHERE name='ai.captions'),
		(SELECT value FROM settings WHERE name='ai.vectors')`).Scan(&captions, &vectors)
	if err != nil || captions != "disabled" || vectors != "local" {
		t.Fatalf("settings after upgrade = %q, %q, %v", captions, vectors, err)
	}
	var tables int
	err = settings.db.QueryRow(`SELECT COUNT(*) FROM sqlite_schema WHERE name='remote_ai_settings'`).Scan(&tables)
	if err != nil || tables != 0 {
		t.Fatalf("legacy credential tables after upgrade = %d, %v", tables, err)
	}
}

func TestSettingsDisableBlocksInferenceRequests(t *testing.T) {
	_, settings, client, _ := mustSettingsRouter(t, []string{"admin"})
	modelClient := auxiliaryMessaging{Client: client, settings: settings}
	for _, model := range auxiliarySettings[:3] {
		request := contract.SettingsUpdateRequest{Name: model.name, Value: "local"}
		if _, err := settings.update(t.Context(), request); err != nil {
			t.Fatal(err)
		}
		request.Value = "disabled"
		if _, err := settings.update(t.Context(), request); err != nil {
			t.Fatal(err)
		}
		subject := "moments." + model.rpcModule + ".rpc.test"
		if err := modelClient.Request(t.Context(), subject, nil, nil); !errors.Is(err, errAuxiliaryServiceDisabled) {
			t.Fatalf("disabled request for %s returned %v", model.name, err)
		}
	}
}
