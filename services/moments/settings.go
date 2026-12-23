package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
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

// modelPolicySettings defines the persisted default-on policies independently of service modes.
var modelPolicySettings = []struct{ name, description string }{
	{contract.ModelOffloadSetting, "Unload AI models after 5 minutes of inactivity"},
	{contract.SingleBackgroundModelSetting, "Use a single background model and unload before switching workers"},
}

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
	for _, policy := range modelPolicySettings {
		if _, err := tx.Exec(`INSERT INTO settings (name, value, description) VALUES (?, 'true', ?)
			ON CONFLICT(name) DO UPDATE SET description=excluded.description`, policy.name, policy.description); err != nil {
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
	db     *sql.DB
	client messaging.Client
	// modelClient reaches the model workers over the auxiliary NATS connection.
	modelClient      messaging.Client
	verifier         authtoken.Verifier
	log              logger.Logger
	changes          sync.Mutex
	modes            sync.Map
	pending          map[string]string
	aiStartRequested atomic.Bool
}

func newApplicationSettings(ctx context.Context, db *sql.DB, client messaging.Client, verifier authtoken.Verifier, log logger.Logger) (*applicationSettings, error) {
	settings := &applicationSettings{db: db, client: client, verifier: verifier, log: log, pending: make(map[string]string, len(auxiliarySettings))}
	for index, setting := range auxiliarySettings {
		var value string
		if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE name=?`, setting.name).Scan(&value); err != nil {
			return nil, err
		}
		settings.modes.Store(setting.name, value)
		action := auxiliaryServiceAction(value)
		if index < 3 {
			action = "stop"
		}
		settings.pending[setting.unit] = action
	}
	for _, policy := range modelPolicySettings {
		var value string
		if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE name=?`, policy.name).Scan(&value); err != nil {
			return nil, err
		}
		if value != "true" && value != "false" {
			return nil, fmt.Errorf("invalid saved model policy %s", policy.name)
		}
		settings.modes.Store(policy.name, value)
	}
	settings.modelClient = client
	return settings, nil
}

// offloadPolicy reads the startup-safe saved policy without waiting for service actions.
func (s *applicationSettings) offloadPolicy() contract.ModelOffloadPolicy {
	value, _ := s.modes.Load(contract.ModelOffloadSetting)
	return contract.ModelOffloadPolicy{Enabled: value == "true"}
}

// syncOffload applies the saved policy to enabled workers and retries failures on reconciliation.
func (s *applicationSettings) syncOffload(ctx context.Context) error {
	policy := s.offloadPolicy()
	var failures []error
	for _, service := range auxiliarySettings[:3] {
		if !s.local(service.name) {
			continue
		}
		requestCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		var reply struct {
			Enabled *bool `json:"enabled"`
		}
		err := s.modelClient.Request(requestCtx, "moments."+service.rpcModule+".rpc.offload", policy, &reply)
		cancel()
		if err == nil && (reply.Enabled == nil || *reply.Enabled != policy.Enabled) {
			err = errors.New("model worker did not acknowledge offload policy")
		}
		if err != nil {
			s.log.Error("Moments model offload policy failed", "model", service.rpcModule, "error", err)
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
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
			_ = s.syncOffload(ctx)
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
		if !strings.HasPrefix(subject, "moments."+service.rpcModule+".rpc.") {
			continue
		}
		if !client.settings.local(service.name) || (service.rpcModule != "media" && !client.settings.aiStartRequested.Load()) {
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
	for _, policy := range modelPolicySettings {
		if request.Name == policy.name {
			return s.updateModelPolicy(ctx, request.Name, request.Value, policy.description)
		}
	}
	if request.Value != "disabled" && request.Value != "local" {
		return contract.Setting{}, huma.Error422UnprocessableEntity("service setting must be enabled or disabled")
	}
	s.changes.Lock()
	defer s.changes.Unlock()
	for index, service := range auxiliarySettings {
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
		if index < 3 && !s.aiStartRequested.Load() {
			action = "stop"
		}
		s.pending[service.unit] = action
		if err := s.apply(ctx, service.unit, action); err != nil {
			if index < 3 && action == "start" {
				delete(s.pending, service.unit)
				return item, huma.Error503ServiceUnavailable("setting saved; AI service start requires a manual retry")
			}
			return item, huma.Error503ServiceUnavailable("setting saved; service action will be retried")
		}
		return item, nil
	}
	return contract.Setting{}, huma.Error422UnprocessableEntity("unknown auxiliary service setting")
}

// startAIModels starts only enabled AI services and keeps the start permission in memory.
func (s *applicationSettings) startAIModels(ctx context.Context) ([]string, error) {
	s.changes.Lock()
	defer s.changes.Unlock()
	s.aiStartRequested.Store(true)
	started := make([]string, 0, len(auxiliarySettings[:3]))
	var failures []error
	for _, service := range auxiliarySettings[:3] {
		if !s.local(service.name) {
			continue
		}
		s.pending[service.unit] = "start"
		if err := s.apply(ctx, service.unit, "start"); err != nil {
			delete(s.pending, service.unit)
			failures = append(failures, fmt.Errorf("start %s: %w", service.name, err))
			continue
		}
		started = append(started, service.name)
	}
	return started, errors.Join(failures...)
}

// restartAIModel stops and starts one saved-enabled model without scheduling retries.
func (s *applicationSettings) restartAIModel(ctx context.Context, id string) error {
	unit := ""
	for _, service := range auxiliarySettings[:3] {
		if aiModelID(service.name) == id {
			unit = service.unit
			if !s.local(service.name) {
				return errors.New("AI model service is disabled")
			}
			break
		}
	}
	if unit == "" {
		return errors.New("unknown AI model")
	}

	s.changes.Lock()
	defer s.changes.Unlock()
	s.aiStartRequested.Store(false)
	delete(s.pending, unit)
	if err := s.apply(ctx, unit, "stop"); err != nil {
		return fmt.Errorf("stop %s: %w", unit, err)
	}
	if err := s.apply(ctx, unit, "start"); err != nil {
		return fmt.Errorf("start %s: %w", unit, err)
	}
	s.aiStartRequested.Store(true)
	return nil
}

// aiModelID maps a saved AI setting to its public model status identifier.
func aiModelID(setting string) string {
	switch setting {
	case "ai.captions":
		return "caption"
	case "ai.vectors":
		return "embedding"
	case "ai.translate":
		return "translate"
	default:
		return ""
	}
}

// updateModelPolicy persists an administrator policy before applying runtime changes.
func (s *applicationSettings) updateModelPolicy(ctx context.Context, name, value, description string) (contract.Setting, error) {
	if value != "true" && value != "false" {
		return contract.Setting{}, huma.Error422UnprocessableEntity("model policy must be true or false")
	}
	s.changes.Lock()
	defer s.changes.Unlock()
	item := contract.Setting{
		Name: name, Value: value, Description: description,
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE settings SET value=? WHERE name=?`, value, item.Name); err != nil {
		s.log.Error("Moments offload setting update failed", "error", err)
		return contract.Setting{}, huma.Error500InternalServerError("setting update failed")
	}
	s.modes.Store(item.Name, value)
	if name == contract.ModelOffloadSetting {
		if err := s.syncOffload(ctx); err != nil {
			return item, huma.Error503ServiceUnavailable("setting saved; model policy will be retried")
		}
	}
	return item, nil
}

func (s *applicationSettings) registerRPC(server messaging.Server) error {
	validate := validator.New(validator.WithRequiredStructEnabled())
	if err := server.RegisterRPC(contract.ModelOffloadGetRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		var request struct{}
		if err := decodeMomentsRPC(envelope, &request, validate); err != nil {
			s.log.Error("Moments offload policy request rejected", "error", err)
			return nil, err
		}
		return s.offloadPolicy(), nil
	}); err != nil {
		return err
	}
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
	Name string `path:"name" enum:"ai.captions,ai.vectors,ai.translate,ai.offload,ai.singleBackgroundModel,media.processor"`
	Body struct {
		Value string `json:"value" enum:"disabled,local,true,false"`
	}
}

type settingsHTTPListOutput struct {
	Body []contract.Setting
}

type settingsHTTPUpdateOutput struct {
	Body contract.Setting
}

// searchCalibration describes the active model's global similarity cutoff.
type searchCalibration struct {
	Model      string  `json:"model"`
	Threshold  float64 `json:"threshold"`
	Calibrated bool    `json:"calibrated"`
}

type searchCalibrationOutput struct {
	Body searchCalibration
}

type searchCalibrationInput struct {
	GalleryAuth
	Body struct {
		Threshold *float64 `json:"threshold" minimum:"-1" maximum:"1"`
	}
}

func (s *applicationSettings) mountHTTP(api huma.API) {
	huma.Get(api, "/api/search-calibration", func(ctx context.Context, input *GalleryAuth) (*searchCalibrationOutput, error) {
		if err := s.authorize(ctx, accessToken(input.Authorization, input.AccessToken)); err != nil {
			return nil, err
		}
		calibration := searchCalibration{Model: "e5", Threshold: 0.75}
		err := s.db.QueryRowContext(ctx, `SELECT threshold FROM search_calibration WHERE model='e5'`).Scan(&calibration.Threshold)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			s.log.Error("Moments search calibration lookup failed", "error", err)
			return nil, huma.Error500InternalServerError("search calibration lookup failed")
		}
		calibration.Calibrated = err == nil
		return &searchCalibrationOutput{Body: calibration}, nil
	})
	huma.Put(api, "/api/search-calibration", func(ctx context.Context, input *searchCalibrationInput) (*searchCalibrationOutput, error) {
		if err := s.authorize(ctx, accessToken(input.Authorization, input.AccessToken)); err != nil {
			return nil, err
		}
		if input.Body.Threshold == nil || math.IsNaN(*input.Body.Threshold) || math.IsInf(*input.Body.Threshold, 0) || *input.Body.Threshold < -1 || *input.Body.Threshold > 1 {
			return nil, huma.Error422UnprocessableEntity("invalid similarity threshold")
		}
		threshold := *input.Body.Threshold
		_, err := s.db.ExecContext(ctx, `INSERT INTO search_calibration(model,threshold) VALUES('e5',?) ON CONFLICT(model) DO UPDATE SET threshold=excluded.threshold`, threshold)
		if err != nil {
			s.log.Error("Moments search calibration update failed", "error", err)
			return nil, huma.Error500InternalServerError("search calibration update failed")
		}
		return &searchCalibrationOutput{Body: searchCalibration{Model: "e5", Threshold: threshold, Calibrated: true}}, nil
	})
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
	huma.Post(api, "/api/settings/ai/start", func(ctx context.Context, input *settingsAIStartInput) (*settingsAIStartOutput, error) {
		if err := s.authorize(ctx, accessToken(input.Authorization, input.AccessToken)); err != nil {
			return nil, err
		}
		started, err := s.startAIModels(ctx)
		if err != nil {
			return nil, huma.Error503ServiceUnavailable("AI model start failed; retry manually")
		}
		return &settingsAIStartOutput{Body: settingsAIStartResponse{Started: started}}, nil
	})
	huma.Post(api, "/api/ai-metadata/cleanup", func(ctx context.Context, input *settingsAIMetadataCleanupInput) (*settingsAIMetadataCleanupOutput, error) {
		token := accessToken(input.Authorization, input.AccessToken)
		if err := s.authorize(ctx, token); err != nil {
			return nil, err
		}
		requestCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		var response contract.AIMetadataCleanupResponse
		err := s.client.Request(
			requestCtx,
			contract.AIMetadataCleanupRPCSubject,
			contract.AIMetadataCleanupRequest{AccessToken: token},
			&response,
		)
		if err != nil {
			s.log.Error("Moments AI metadata cleanup RPC failed", "error", err)
			return nil, huma.Error503ServiceUnavailable("AI metadata cleanup failed")
		}
		if response.Deleted < 0 {
			s.log.Error("Moments AI metadata cleanup returned an invalid count")
			return nil, huma.Error500InternalServerError("AI metadata cleanup response was invalid")
		}
		return &settingsAIMetadataCleanupOutput{Body: response}, nil
	})
}

// settingsAIStartInput authenticates the explicit administrator model-start action.
type settingsAIStartInput struct {
	GalleryAuth
	Body struct{}
}

// settingsAIStartResponse lists the persisted-enabled AI services started by the action.
type settingsAIStartResponse struct {
	Started []string `json:"started"`
}

// settingsAIStartOutput returns the models started by the explicit action.
type settingsAIStartOutput struct {
	Body settingsAIStartResponse
}

// settingsAIMetadataCleanupInput authenticates the destructive cleanup action.
type settingsAIMetadataCleanupInput struct {
	GalleryAuth
	Body struct{}
}

// settingsAIMetadataCleanupOutput reports the generated metadata rows removed.
type settingsAIMetadataCleanupOutput struct {
	Body contract.AIMetadataCleanupResponse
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
