package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/shared/browserauth"
	"lite-nas/shared/roleauth"
)

// aiModelStatus reports runtime facts about one configured Moments model.
type aiModelStatus struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Status          string `json:"status"`
	Version         string `json:"version,omitempty"`
	Variant         string `json:"variant,omitempty"`
	Processes       int    `json:"processes"`
	Configured      bool   `json:"configured"`
	LastError       string `json:"lastError,omitempty"`
	ReloadSupported bool   `json:"reloadSupported"`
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
	ModelID       string `path:"modelId" minLength:"1" maxLength:"32" pattern:"^(blip|embedding)$"`
	Body          struct{}
}

type aiModelsOutput struct {
	Body struct {
		Models []aiModelStatus `json:"models"`
	}
}

type aiModelReloadOutput struct {
	Body struct {
		Model aiModelStatus `json:"model"`
	}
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
	output.Body.Models = c.places.modelStatuses()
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

// modelStatuses snapshots both configured workers while inference and lifecycle changes are paused.
func (places *cityIndex) modelStatuses() []aiModelStatus {
	places.captionMu.Lock()
	defer places.captionMu.Unlock()
	places.modelMu.Lock()
	defer places.modelMu.Unlock()
	return []aiModelStatus{places.captionStatus(), places.embeddingStatus()}
}

// captionStatus reports BLIP's process, configured state, and pinned revision.
func (places *cityIndex) captionStatus() aiModelStatus {
	status := aiModelStatus{ID: "blip", Name: "BLIP image captions", Configured: places.captionScript != "", ReloadSupported: places.captionScript != ""}
	status.Version = markerRevision("/usr/local/lib/lite-nas/moments/blip-model/.lite-nas-revision")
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
	status := aiModelStatus{ID: "embedding", Name: "Text embeddings", Configured: places.embeddingScript != "", ReloadSupported: places.embeddingScript != ""}
	status.Variant = places.embeddingModel
	modelDirectory := "/usr/local/lib/lite-nas/moments/e5-model"
	if places.embeddingModel == "embeddinggemma" {
		modelDirectory = "/usr/local/lib/lite-nas/moments/embeddinggemma-model"
	}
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
	places.captionMu.Lock()
	defer places.captionMu.Unlock()
	places.modelMu.Lock()
	defer places.modelMu.Unlock()
	if places.modelContext != nil {
		ctx = places.modelContext
	}
	switch id {
	case "blip":
		if places.captionScript == "" {
			return aiModelStatus{}, errors.New("BLIP worker is disabled")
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
