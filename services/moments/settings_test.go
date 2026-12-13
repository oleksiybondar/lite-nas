package main

import (
	"context"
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
	action contract.AuxiliaryServiceRequest
}

func (client *settingsTestClient) Request(ctx context.Context, subject string, request, response any) error {
	if subject != contract.AuxiliaryServiceRPCSubject {
		return client.RecordingClient.Request(ctx, subject, request, response)
	}
	client.action = request.(contract.AuxiliaryServiceRequest)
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
	auth := authStub{session: browserauth.Session{UserID: "alice"}}
	scans := newScanManager(store, auth, fileServiceClient{}, &cityIndex{settings: settings})
	return newRouterWithScanManager(auth, "", store, fileServiceClient{}, "", "", nil, scans), settings, client, token
}

func TestSettingsDefaultModes(t *testing.T) {
	_, settings, _, _ := mustSettingsRouter(t, []string{"admin"})
	values, err := settings.list(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{"ai.captions": "disabled", "ai.vectors": "disabled", "ai.translate": "disabled", contract.MediaProcessorSetting: "disabled"}
	for _, setting := range values {
		if setting.Value == expected[setting.Name] {
			delete(expected, setting.Name)
		}
	}
	if len(expected) != 0 {
		t.Fatalf("missing default settings: %v", expected)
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
	for mode, action := range map[string]string{"local": "start", "disabled": "stop"} {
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
