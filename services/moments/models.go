package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/shared/browserauth"
	contract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/roleauth"
)

// aiModelStatus reports runtime facts about one configured Moments model.
type aiModelStatus struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Status           string `json:"status"`
	Version          string `json:"version,omitempty"`
	Variant          string `json:"variant,omitempty"`
	Processes        int    `json:"processes"`
	Configured       bool   `json:"configured"`
	LastError        string `json:"lastError,omitempty"`
	ReloadSupported  bool   `json:"reloadSupported"`
	UpgradeSupported bool   `json:"upgradeSupported"`
	UpgradeStatus    string `json:"upgradeStatus"`
	UpgradeError     string `json:"upgradeError,omitempty"`
}

// aiModelsController owns administrator-only model inspection and reload APIs.
type aiModelsController struct {
	auth   browserauth.AuthService
	places *cityIndex
}

type aiModelsInput struct {
	Authorization string `header:"Authorization"`
	AccessToken   string `cookie:"lite-nas-at"`
}

type aiModelReloadInput struct {
	Authorization string `header:"Authorization"`
	AccessToken   string `cookie:"lite-nas-at"`
	ModelID       string `path:"modelId" minLength:"1" maxLength:"32" pattern:"^(caption|embedding)$"`
	Body          struct{}
}

// aiModelRestartInput selects one enabled model worker for an explicit process restart.
type aiModelRestartInput struct {
	Authorization string `header:"Authorization"`
	AccessToken   string `cookie:"lite-nas-at"`
	ModelID       string `path:"modelId" enum:"caption,embedding,translate"`
	Body          struct{}
}

type aiModelsOutput struct {
	Body struct {
		Models []aiModelStatus `json:"models"`
	}
}

// aiModelRestartOutput acknowledges a completed manual worker restart.
type aiModelRestartOutput struct {
	Body struct {
		Restarted bool `json:"restarted"`
	}
}

type aiModelReloadOutput struct {
	Body struct {
		Model aiModelStatus `json:"model"`
	}
}

type aiModelUpgradeInput struct {
	Authorization string `header:"Authorization"`
	AccessToken   string `cookie:"lite-nas-at"`
	ModelID       string `path:"modelId" minLength:"9" maxLength:"9" pattern:"^embedding$"`
	Body          struct{}
}

type aiModelUpgradeOutput = aiModelReloadOutput

// aiModelUnloadInput restricts administrator unloads to the three model identities.
type aiModelUnloadInput struct {
	Authorization string `header:"Authorization"`
	AccessToken   string `cookie:"lite-nas-at"`
	ModelID       string `path:"modelId" enum:"caption,embedding,translate"`
	Body          struct{}
}

// aiModelUnloadOutput acknowledges memory release without loading the model for status.
type aiModelUnloadOutput struct {
	Body contract.ModelUnloadResponse
}

// unload frees one model without changing its service or automatic eviction policy.
func (c aiModelsController) unload(ctx context.Context, input *aiModelUnloadInput) (*aiModelUnloadOutput, error) {
	if err := c.authorize(&aiModelsInput{Authorization: input.Authorization, AccessToken: input.AccessToken}); err != nil {
		return nil, err
	}
	if err := c.places.unloadModel(ctx, input.ModelID); err != nil {
		return nil, huma.Error503ServiceUnavailable("model offload failed")
	}
	return &aiModelUnloadOutput{Body: contract.ModelUnloadResponse{Unloaded: true}}, nil
}

// unloadModel waits for a worker's serialized inference and requires a release acknowledgment.
func (places *cityIndex) unloadModel(ctx context.Context, id string) error {
	worker := ""
	switch id {
	case "caption":
		worker = "captions"
	case "embedding":
		worker = "vectors"
	case "translate":
		worker = "translate"
	default:
		return errors.New("unknown model")
	}
	if places == nil || places.messaging == nil {
		err := errors.New("model offload requires a model service")
		slog.Error("Moments model offload failed", "worker", worker, "error", err)
		return err
	}
	requestCtx, cancel := context.WithTimeout(ctx, 300*time.Second)
	defer cancel()
	var response contract.ModelUnloadResponse
	err := places.messaging.Request(requestCtx, "moments."+worker+".rpc.unload", struct{}{}, &response)
	if err == nil && !response.Unloaded {
		err = errors.New("worker did not acknowledge model unload")
	}
	if err != nil {
		slog.Error("Moments model offload failed", "worker", worker, "error", err)
	}
	return err
}

// authorize requires a verified administrator role for model controls.
func (c aiModelsController) authorize(input *aiModelsInput) error {
	session, err := c.auth.Me(time.Now(), accessToken(input.Authorization, input.AccessToken))
	if err != nil {
		return authError(err)
	}
	if !roleauth.MatchesRequirement(session.Roles, roleauth.RequirementAdministrator) {
		return huma.Error403Forbidden("administrator role required")
	}
	return nil
}

// list returns bounded runtime information without exposing host paths or arguments.
func (c aiModelsController) list(ctx context.Context, input *aiModelsInput) (*aiModelsOutput, error) {
	if err := c.authorize(input); err != nil {
		return nil, err
	}
	output := &aiModelsOutput{}
	output.Body.Models = c.places.modelStatuses(ctx)
	return output, nil
}

// reload replaces one resident worker after serializing against model requests.
func (c aiModelsController) reload(ctx context.Context, input *aiModelReloadInput) (*aiModelReloadOutput, error) {
	if err := c.authorize(&aiModelsInput{Authorization: input.Authorization, AccessToken: input.AccessToken}); err != nil {
		return nil, err
	}
	status, err := c.places.reloadModel(ctx, input.ModelID)
	if err != nil {
		return nil, huma.Error503ServiceUnavailable(err.Error())
	}
	output := &aiModelReloadOutput{}
	output.Body.Model = status
	return output, nil
}

// restart manually stops and starts one saved-enabled AI service.
func (c aiModelsController) restart(ctx context.Context, input *aiModelRestartInput) (*aiModelRestartOutput, error) {
	if err := c.authorize(&aiModelsInput{Authorization: input.Authorization, AccessToken: input.AccessToken}); err != nil {
		return nil, err
	}
	if c.places == nil || c.places.settings == nil {
		return nil, huma.Error503ServiceUnavailable("AI service control is unavailable")
	}
	if err := c.places.settings.restartAIModel(ctx, input.ModelID); err != nil {
		return nil, huma.Error503ServiceUnavailable("AI service restart failed")
	}
	output := &aiModelRestartOutput{}
	output.Body.Restarted = true
	return output, nil
}

// upgrade fetches and validates the latest compatible ONNX revision for one configured vector model.
func (c aiModelsController) upgrade(ctx context.Context, input *aiModelUpgradeInput) (*aiModelUpgradeOutput, error) {
	if err := c.authorize(&aiModelsInput{Authorization: input.Authorization, AccessToken: input.AccessToken}); err != nil {
		return nil, err
	}
	status, err := c.places.upgradeModel(ctx, input.ModelID)
	if err != nil {
		return nil, huma.Error503ServiceUnavailable(err.Error())
	}
	output := &aiModelUpgradeOutput{}
	output.Body.Model = status
	return output, nil
}

// modelStatuses snapshots configured workers while inference and lifecycle changes are paused.
func (places *cityIndex) modelStatuses(ctx context.Context) []aiModelStatus {
	places.captionMu.Lock()
	defer places.captionMu.Unlock()
	places.embeddingMu.Lock()
	defer places.embeddingMu.Unlock()
	places.modelMu.Lock()
	defer places.modelMu.Unlock()
	if places.messaging != nil {
		return []aiModelStatus{
			places.remoteModelStatus(ctx, "caption", "SmolVLM image captions", "moments.captions.rpc.status", places.captionScript != "" && places.permitsModel("CAPTION"), ""),
			places.remoteModelStatus(ctx, "embedding", "Text embeddings", "moments.vectors.rpc.status", places.embeddingScript != "" && places.permitsModel("VECTOR"), places.embeddingModel),
			places.remoteModelStatus(ctx, "translate", "OPUS translations", "moments.translate.rpc.status", places.permitsModel("TRANSLATION"), "opus-mt-onnx"),
		}
	}
	return []aiModelStatus{places.captionStatus(), places.embeddingStatus()}
}

// remoteModelStatus maps a model-service health reply into the existing admin API status.
func (places *cityIndex) remoteModelStatus(ctx context.Context, id, name, subject string, configured bool, variant string) aiModelStatus {
	status := aiModelStatus{ID: id, Name: name, Variant: variant, Configured: configured, ReloadSupported: configured && id != "translate", UpgradeSupported: configured && id == "embedding"}
	if !configured {
		status.Status = "disabled"
		return status
	}
	var response struct {
		Ready            bool   `json:"ready"`
		Configured       bool   `json:"configured"`
		Version          string `json:"version"`
		Variant          string `json:"variant"`
		Processes        int    `json:"processes"`
		UpgradeSupported bool   `json:"upgrade_supported"`
		UpgradeStatus    string `json:"upgrade_status"`
		UpgradeError     string `json:"upgrade_error"`
	}
	if err := requestModelService(ctx, places.messaging, subject, struct{}{}, &response, 5*time.Second); err != nil {
		status.Status = "failed"
		status.LastError = err.Error()
		return status
	}
	status.Version = response.Version
	if response.Variant != "" {
		status.Variant = response.Variant
	}
	status.Processes = response.Processes
	status.UpgradeSupported = response.UpgradeSupported && id == "embedding"
	status.UpgradeStatus = response.UpgradeStatus
	status.UpgradeError = response.UpgradeError
	if response.Ready && response.Configured {
		status.Status = "running"
		return status
	}
	status.Status = "failed"
	status.LastError = "model service is not ready"
	return status
}

// upgradeModel asks the configured vectors service to download, validate, and activate its latest ONNX model.
func (places *cityIndex) upgradeModel(ctx context.Context, id string) (aiModelStatus, error) {
	if places.messaging == nil {
		return aiModelStatus{}, errors.New("upstream model upgrades require the vectors service")
	}
	if id != "embedding" {
		return aiModelStatus{}, errors.New("only ONNX embedding models support upstream upgrades")
	}
	if places.embeddingScript == "" || !places.permitsModel("VECTOR") {
		return aiModelStatus{}, errors.New("embedding model is disabled")
	}
	var response struct {
		Accepted      bool   `json:"accepted"`
		Version       string `json:"version"`
		Variant       string `json:"variant"`
		UpgradeStatus string `json:"upgrade_status"`
	}
	if err := requestModelService(ctx, places.messaging, "moments.vectors.rpc.upgrade", struct{}{}, &response, 5*time.Second); err != nil {
		return aiModelStatus{ID: id, Name: "Text embeddings", Variant: places.embeddingModel, Configured: true, Status: "failed", LastError: err.Error(), ReloadSupported: true, UpgradeSupported: true}, err
	}
	if !response.Accepted {
		return aiModelStatus{}, errors.New("vectors service did not accept the model upgrade request")
	}
	status := places.remoteModelStatus(ctx, id, "Text embeddings", "moments.vectors.rpc.status", true, places.embeddingModel)
	if response.Version != "" {
		status.Version = response.Version
	}
	if response.Variant != "" {
		status.Variant = response.Variant
	}
	return status, nil
}

// captionStatus reports the caption worker's process, configured state, and pinned revision.
func (places *cityIndex) captionStatus() aiModelStatus {
	status := aiModelStatus{ID: "caption", Name: "SmolVLM image captions", Configured: places.captionScript != "" && places.permitsModel("CAPTION"), ReloadSupported: places.captionScript != "" && places.permitsModel("CAPTION")}
	status.Version = markerRevision("/usr/local/lib/lite-nas/moments/smolvlm-model/.lite-nas-revision")
	if places.captionWorker != nil && !places.captionWorker.failed && processIsAlive(places.captionWorker.command) {
		status.Processes = 1
	}
	if !status.Configured {
		status.Status = "disabled"
	} else if status.Processes == 1 && !places.captionWorker.failed {
		status.Status = "running"
	} else {
		status.Status = "failed"
		status.LastError = places.captionError
		if status.LastError == "" {
			status.LastError = "worker process is not running"
		}
	}
	return status
}

// embeddingStatus reports the configured vector model's process and revision.
func (places *cityIndex) embeddingStatus() aiModelStatus {
	status := aiModelStatus{ID: "embedding", Name: "Text embeddings", Configured: places.embeddingScript != "" && places.permitsModel("VECTOR"), ReloadSupported: places.embeddingScript != "" && places.permitsModel("VECTOR")}
	status.Variant = places.embeddingModel
	modelDirectory := "/usr/local/lib/lite-nas/moments/e5-model"
	status.Version = markerRevision(filepath.Join(modelDirectory, ".lite-nas-revision"))
	if places.embeddingWorker != nil && embeddingProcessIsAlive(places.embeddingWorker) {
		status.Processes = 1
	}
	if !status.Configured {
		status.Status = "disabled"
	} else if status.Processes == 1 {
		status.Status = "running"
	} else {
		status.Status = "failed"
		status.LastError = places.embeddingError
		if status.LastError == "" {
			status.LastError = "worker process is not running"
		}
	}
	return status
}

// processIsAlive checks the owned child without issuing any signal to it.
func processIsAlive(command *exec.Cmd) bool {
	return command != nil && command.Process != nil && command.Process.Signal(syscall.Signal(0)) == nil
}

// embeddingProcessIsAlive checks both the worker bridge and its child process.
func embeddingProcessIsAlive(worker *embeddingWorker) bool {
	select {
	case <-worker.done:
		return false
	default:
		return processIsAlive(worker.command)
	}
}

// markerRevision returns only the bounded pinned revision string.
func markerRevision(path string) string {
	data, err := os.ReadFile(path)
	if err != nil || len(data) > 64 {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// reloadModel restarts a configured worker after current inference finishes.
func (places *cityIndex) reloadModel(ctx context.Context, id string) (aiModelStatus, error) {
	if places.messaging != nil {
		var subject string
		var name, variant string
		var configured bool
		switch id {
		case "caption":
			places.captionMu.Lock()
			defer places.captionMu.Unlock()
			subject, name, configured = "moments.captions.rpc.reload", "SmolVLM image captions", places.captionScript != "" && places.permitsModel("CAPTION")
		case "embedding":
			places.embeddingMu.Lock()
			defer places.embeddingMu.Unlock()
			if places.embeddingWorker != nil {
				places.embeddingWorker.mu.Lock()
				defer places.embeddingWorker.mu.Unlock()
			}
			subject, name, variant, configured = "moments.vectors.rpc.reload", "Text embeddings", places.embeddingModel, places.embeddingScript != "" && places.permitsModel("VECTOR")
		default:
			return aiModelStatus{}, errors.New("unknown model")
		}
		if !configured {
			return aiModelStatus{}, errors.New("model service is disabled")
		}
		var response struct {
			Ready bool `json:"ready"`
		}
		if err := requestModelService(ctx, places.messaging, subject, struct{}{}, &response, 300*time.Second); err != nil {
			status := aiModelStatus{ID: id, Name: name, Variant: variant, Configured: true, Status: "failed", LastError: err.Error(), ReloadSupported: true}
			return status, err
		}
		statusSubject := "moments.vectors.rpc.status"
		if id == "caption" {
			statusSubject = "moments.captions.rpc.status"
		}
		return places.remoteModelStatus(ctx, id, name, statusSubject, true, variant), nil
	}
	if id == "caption" {
		places.captionMu.Lock()
		defer places.captionMu.Unlock()
	} else {
		places.embeddingMu.Lock()
		defer places.embeddingMu.Unlock()
	}
	places.modelMu.Lock()
	defer places.modelMu.Unlock()
	if places.modelContext != nil {
		ctx = places.modelContext
	}
	switch id {
	case "caption":
		if places.captionScript == "" {
			return aiModelStatus{}, errors.New("caption worker is disabled")
		}
		if places.captionWorker != nil {
			places.captionWorker.close()
			places.captionWorker = nil
		}
		worker := startCaptionWorkerLocked(ctx, places)
		if worker == nil {
			places.captionError = "worker failed to start or report ready"
			return places.captionStatus(), errors.New(places.captionError)
		}
		places.captionWorker = worker
		places.captionError = ""
		return places.captionStatus(), nil
	case "embedding":
		if places.embeddingScript == "" {
			return aiModelStatus{}, errors.New("embedding worker is disabled")
		}
		if places.embeddingWorker != nil {
			places.embeddingWorker.close()
			places.embeddingWorker = nil
		}
		worker, err := startEmbeddingWorker(ctx, places)
		if err != nil {
			places.embeddingError = err.Error()
			return places.embeddingStatus(), fmt.Errorf("embedding worker reload failed: %w", err)
		}
		places.embeddingWorker = worker
		places.embeddingError = ""
		return places.embeddingStatus(), nil
	default:
		return aiModelStatus{}, errors.New("unknown model")
	}
}
