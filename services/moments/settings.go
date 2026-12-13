package main

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-playground/validator/v10"

	"lite-nas/shared/authtoken"
	contract "lite-nas/shared/contracts/moments"
	services "lite-nas/shared/contracts/servicesmanager"
	"lite-nas/shared/logger"
	"lite-nas/shared/messaging"
	"lite-nas/shared/roleauth"
	"lite-nas/shared/workers"
)

const mediaProcessorUnit = "lite-nas-moments-media-processor.service"

var auxiliarySettings = []struct{ name, unit, description, rpcModule string }{
	{"ai.captions", "lite-nas-moments-captions.service", "Generate image captions", "captions"},
	{"ai.vectors", "lite-nas-moments-vectors.service", "Generate embeddings for semantic search", "vectors"},
	{"ai.translate", "lite-nas-moments-translate.service", "Translate captions and metadata", "translate"},
	{contract.MediaProcessorSetting, mediaProcessorUnit, "Extract metadata from gallery files", "media"},
}

var errAuxiliaryServiceDisabled = errors.New("Moments auxiliary service is disabled")

func createSettings(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS settings (
   name TEXT NOT NULL PRIMARY KEY, value TEXT NOT NULL, description TEXT NOT NULL
 )`); err != nil {
		return err
	}
	for _, setting := range auxiliarySettings {
		if _, err := tx.Exec(`INSERT INTO settings (name, value, description) VALUES (?, 'disabled', ?) ON CONFLICT(name) DO NOTHING`, setting.name, setting.description); err != nil {
			return err
		}
	}
	// An upgrade leaves previously disabled models disabled and retires remote credentials.
	_, err = tx.Exec(`UPDATE settings SET value='disabled' WHERE value='remote';
		DROP TABLE IF EXISTS remote_ai_settings`)
	if err != nil {
		return err
	}
	return tx.Commit()
}

type applicationSettings struct {
	db       *sql.DB
	client   messaging.Client
	verifier authtoken.Verifier
	log      logger.Logger
	changes  sync.Mutex
	modes    sync.Map
	pending  map[string]string
}

func newApplicationSettings(ctx context.Context, db *sql.DB, client messaging.Client, verifier authtoken.Verifier, log logger.Logger) (*applicationSettings, error) {
	settings := &applicationSettings{db: db, client: client, verifier: verifier, log: log, pending: make(map[string]string, len(auxiliarySettings))}
	for _, setting := range auxiliarySettings {
		var value string
		if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE name=?`, setting.name).Scan(&value); err != nil {
			return nil, err
		}
		settings.modes.Store(setting.name, value)
		settings.pending[setting.unit] = auxiliaryServiceAction(value)
	}
	return settings, nil
}

func auxiliaryServiceAction(value string) string {
	if value == "local" {
		return "start"
	}
	return "stop"
}

func (s *applicationSettings) local(name string) bool {
	value, exists := s.modes.Load(name)
	return exists && value == "local"
}

func (s *applicationSettings) apply(ctx context.Context, unit, action string) error {
	requestCtx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	var reply services.ActionResponse
	err := s.client.Request(requestCtx, contract.AuxiliaryServiceRPCSubject, contract.AuxiliaryServiceRequest{Unit: unit, Action: action}, &reply)
	if err != nil || !reply.Completed {
		if err == nil {
			err = errors.New("services manager did not complete the action")
		}
		s.log.Error("Moments auxiliary service action failed", "unit", unit, "action", action, "error", err)
		return err
	}
	delete(s.pending, unit)
	return nil
}

// reconcile retries unapplied service actions after boot or a transient control failure.
func (s *applicationSettings) reconcile(ctx context.Context) {
	workers.NewBaseWorker(func(ctx context.Context) {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for ctx.Err() == nil {
			s.changes.Lock()
			for unit, action := range s.pending {
				if ctx.Err() != nil {
					break
				}
				_ = s.apply(ctx, unit, action)
			}
			s.changes.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}).Start(ctx)
}

// auxiliaryMessaging checks the current mode for every auxiliary service request, including retries.
type auxiliaryMessaging struct {
	messaging.Client
	settings *applicationSettings
}

func (client auxiliaryMessaging) Request(ctx context.Context, subject string, request, response any) error {
	for _, service := range auxiliarySettings {
		if strings.HasPrefix(subject, "moments."+service.rpcModule+".rpc.") && !client.settings.local(service.name) {
			return errAuxiliaryServiceDisabled
		}
	}
	return client.Client.Request(ctx, subject, request, response)
}

func (s *applicationSettings) authorize(ctx context.Context, token string) error {
	claims, err := authtoken.VerifyLive(ctx, s.client, s.verifier, token)
	if err != nil {
		return huma.Error401Unauthorized("valid access token required")
	}
	if !roleauth.MatchesRequirement(claims.Roles, roleauth.RequirementAdministrator) {
		return huma.Error403Forbidden("administrator role required")
	}
	return nil
}

func (s *applicationSettings) list(ctx context.Context) ([]contract.Setting, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name, value, description FROM settings ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	settings := make([]contract.Setting, 0)
	for rows.Next() {
		var item contract.Setting
		if err := rows.Scan(&item.Name, &item.Value, &item.Description); err != nil {
			return nil, err
		}
		settings = append(settings, item)
	}
	return settings, rows.Err()
}

func (s *applicationSettings) update(ctx context.Context, request contract.SettingsUpdateRequest) (contract.Setting, error) {
	if request.Value != "disabled" && request.Value != "local" {
		return contract.Setting{}, huma.Error422UnprocessableEntity("service setting must be enabled or disabled")
	}
	s.changes.Lock()
	defer s.changes.Unlock()
	for _, service := range auxiliarySettings {
		if service.name != request.Name {
			continue
		}
		item := contract.Setting{Name: service.name, Value: request.Value, Description: service.description}
		if _, err := s.db.ExecContext(ctx, `UPDATE settings SET value=? WHERE name=?`, item.Value, item.Name); err != nil {
			s.log.Error("Moments setting update failed", "error", err)
			return contract.Setting{}, huma.Error500InternalServerError("setting update failed")
		}
		s.modes.Store(item.Name, item.Value)
		action := auxiliaryServiceAction(item.Value)
		s.pending[service.unit] = action
		if err := s.apply(ctx, service.unit, action); err != nil {
			return item, huma.Error503ServiceUnavailable("setting saved; service action will be retried")
		}
		return item, nil
	}
	return contract.Setting{}, huma.Error422UnprocessableEntity("unknown auxiliary service setting")
}

func (s *applicationSettings) registerRPC(server messaging.Server) error {
	validate := validator.New(validator.WithRequiredStructEnabled())
	if err := server.RegisterRPC(contract.SettingsGetRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		var request contract.SettingsGetRequest
		if err := decodeMomentsRPC(envelope, &request, validate); err != nil {
			return nil, err
		}
		if err := s.authorize(ctx, request.AccessToken); err != nil {
			return nil, err
		}
		return s.list(ctx)
	}); err != nil {
		return err
	}
	return server.RegisterRPC(contract.SettingsUpdateRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		var request contract.SettingsUpdateRequest
		if err := decodeMomentsRPC(envelope, &request, validate); err != nil {
			return nil, err
		}
		if err := s.authorize(ctx, request.AccessToken); err != nil {
			return nil, err
		}
		return s.update(ctx, request)
	})
}

type settingsHTTPUpdateInput struct {
	GalleryAuth
	Name string `path:"name" enum:"ai.captions,ai.vectors,ai.translate,media.processor"`
	Body struct {
		Value string `json:"value" enum:"disabled,local"`
	}
}

type settingsHTTPListOutput struct {
	Body []contract.Setting
}

type settingsHTTPUpdateOutput struct {
	Body contract.Setting
}

func (s *applicationSettings) mountHTTP(api huma.API) {
	huma.Get(api, "/api/settings", func(ctx context.Context, input *GalleryAuth) (*settingsHTTPListOutput, error) {
		if err := s.authorize(ctx, accessToken(input.Authorization, input.AccessToken)); err != nil {
			return nil, err
		}
		items, err := s.list(ctx)
		if err != nil {
			s.log.Error("Moments settings lookup failed", "error", err)
			return nil, huma.Error500InternalServerError("settings lookup failed")
		}
		return &settingsHTTPListOutput{Body: items}, nil
	})
	huma.Put(api, "/api/settings/{name}", func(ctx context.Context, input *settingsHTTPUpdateInput) (*settingsHTTPUpdateOutput, error) {
		token := accessToken(input.Authorization, input.AccessToken)
		if err := s.authorize(ctx, token); err != nil {
			return nil, err
		}
		item, err := s.update(ctx, contract.SettingsUpdateRequest{Name: input.Name, Value: input.Body.Value, AccessToken: token})
		if err != nil {
			return nil, err
		}
		return &settingsHTTPUpdateOutput{Body: item}, nil
	})
}

func (places *cityIndex) permitsModel(kind string) bool {
	if places == nil {
		return true
	}
	var setting string
	switch kind {
	case "CAPTION":
		setting = "ai.captions"
	case "VECTOR":
		setting = "ai.vectors"
	case "TRANSLATION":
		setting = "ai.translate"
	default:
		return true
	}
	return places.settings == nil || places.settings.local(setting)
}

func (places *cityIndex) permitsMediaProcessor() bool {
	return places == nil || places.settings == nil || places.settings.local(contract.MediaProcessorSetting)
}
