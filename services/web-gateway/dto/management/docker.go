package management

import (
	"time"

	"lite-nas/services/web-gateway/dto"
	contract "lite-nas/shared/contracts/dockermanager"
)

// DockerContainerInput accepts only a full Docker container ID.
type DockerContainerInput struct {
	ID string `path:"id" minLength:"64" maxLength:"64" pattern:"^[a-f0-9]{64}$"`
}

// DockerImageInput accepts only a full sha256 Docker image ID.
type DockerImageInput struct {
	ID string `path:"id" minLength:"71" maxLength:"71" pattern:"^sha256:[a-f0-9]{64}$"`
}

// DockerContainersOutput returns the complete container inventory.
type DockerContainersOutput struct{ Body DockerContainersBody }

// DockerContainersBody wraps container data in gateway response metadata.
type DockerContainersBody struct {
	dto.ResponseMeta
	Data []DockerContainer `json:"data"`
}

// DockerContainer is the browser-facing container summary.
type DockerContainer struct {
	ID        string   `json:"id"`
	Names     []string `json:"names"`
	Image     string   `json:"image"`
	ImageID   string   `json:"image_id"`
	State     string   `json:"state"`
	Status    string   `json:"status"`
	IsLiteNAS bool     `json:"is_lite_nas"`
}

// DockerImagesOutput returns the complete Docker image inventory.
type DockerImagesOutput struct{ Body DockerImagesBody }

// DockerImagesBody wraps image data in gateway response metadata.
type DockerImagesBody struct {
	dto.ResponseMeta
	Data []DockerImage `json:"data"`
}

// DockerImage is the browser-facing image summary.
type DockerImage struct {
	ID        string   `json:"id"`
	RepoTags  []string `json:"repo_tags"`
	Size      int64    `json:"size"`
	InUse     bool     `json:"in_use"`
	IsLiteNAS bool     `json:"is_lite_nas"`
}

// NewDockerContainersBody wraps container data with success metadata.
func NewDockerContainersBody(items []contract.Container) DockerContainersBody {
	data := make([]DockerContainer, 0, len(items))
	for _, item := range items {
		data = append(data, DockerContainer{ID: item.ID, Names: item.Names, Image: item.Image, ImageID: item.ImageID, State: item.State, Status: item.Status, IsLiteNAS: item.IsLiteNAS})
	}
	return DockerContainersBody{ResponseMeta: dto.ResponseMeta{Success: true, Timestamp: time.Now()}, Data: data}
}

// NewDockerImagesBody wraps image data with success metadata.
func NewDockerImagesBody(items []contract.Image) DockerImagesBody {
	data := make([]DockerImage, 0, len(items))
	for _, item := range items {
		data = append(data, DockerImage{ID: item.ID, RepoTags: item.RepoTags, Size: item.Size, InUse: item.InUse, IsLiteNAS: item.IsLiteNAS})
	}
	return DockerImagesBody{ResponseMeta: dto.ResponseMeta{Success: true, Timestamp: time.Now()}, Data: data}
}
