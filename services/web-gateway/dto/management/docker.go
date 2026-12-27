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

// DockerCreateInput validates one container creation request at the HTTP boundary.
type DockerCreateInput struct {
	Body DockerCreateBody
}

// DockerCreateBody contains the user-selected image and detached run settings.
type DockerCreateBody struct {
	Image         string            `json:"image" minLength:"1" maxLength:"255" pattern:"^[a-zA-Z0-9][a-zA-Z0-9._:/@-]*$"`
	Name          string            `json:"name" maxLength:"128" pattern:"^$|^[a-zA-Z0-9][a-zA-Z0-9_.-]*$"`
	Command       []string          `json:"command" maxItems:"32"`
	Environment   []string          `json:"environment" maxItems:"64"`
	Ports         []DockerPortBody  `json:"ports" maxItems:"32"`
	Mounts        []DockerMountBody `json:"mounts" maxItems:"32"`
	RestartPolicy string            `json:"restart_policy" enum:"no,always,unless-stopped,on-failure"`
	Interactive   bool              `json:"interactive"`
}

// DockerPortBody bounds one published host port and its container destination.
type DockerPortBody struct {
	Host      uint16 `json:"host" minimum:"1"`
	Container uint16 `json:"container" minimum:"1"`
	Protocol  string `json:"protocol" enum:"tcp,udp"`
}

// DockerMountBody bounds one selected host path or named volume mount.
type DockerMountBody struct {
	Source   string `json:"source" minLength:"1" maxLength:"255"`
	Target   string `json:"target" minLength:"1" maxLength:"255" pattern:"^/"`
	ReadOnly bool   `json:"read_only"`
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
	ID          string                       `json:"id"`
	Names       []string                     `json:"names"`
	Image       string                       `json:"image"`
	ImageID     string                       `json:"image_id"`
	State       string                       `json:"state"`
	Status      string                       `json:"status"`
	IsLiteNAS   bool                         `json:"is_lite_nas"`
	Usage       *contract.ContainerUsage     `json:"usage,omitempty"`
	Networks    []contract.NetworkAttachment `json:"networks,omitempty"`
	NetworkMode string                       `json:"network_mode,omitempty"`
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
	ID        string                       `json:"id"`
	RepoTags  []string                     `json:"repo_tags"`
	Size      int64                        `json:"size"`
	InUse     bool                         `json:"in_use"`
	IsLiteNAS bool                         `json:"is_lite_nas"`
	Networks  []contract.NetworkAttachment `json:"networks,omitempty"`
}

// NewDockerContainersBody wraps container data with success metadata.
func NewDockerContainersBody(items []contract.Container) DockerContainersBody {
	data := make([]DockerContainer, 0, len(items))
	for _, item := range items {
		data = append(data, DockerContainer(item))
	}
	return DockerContainersBody{ResponseMeta: dto.ResponseMeta{Success: true, Timestamp: time.Now()}, Data: data}
}

// NewDockerImagesBody wraps image data with success metadata.
func NewDockerImagesBody(items []contract.Image) DockerImagesBody {
	data := make([]DockerImage, 0, len(items))
	for _, item := range items {
		data = append(data, DockerImage(item))
	}
	return DockerImagesBody{ResponseMeta: dto.ResponseMeta{Success: true, Timestamp: time.Now()}, Data: data}
}

// DockerNetworksOutput returns Docker's network inventory.
type DockerNetworksOutput struct{ Body DockerNetworksBody }

// DockerNetworksBody wraps network data in gateway response metadata.
type DockerNetworksBody struct {
	dto.ResponseMeta
	Data           []DockerNetwork          `json:"data"`
	HostInterfaces []contract.HostInterface `json:"host_interfaces,omitempty"`
}

// DockerNetwork is the browser-facing network summary.
type DockerNetwork struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Driver        string   `json:"driver"`
	Scope         string   `json:"scope"`
	Subnets       []string `json:"subnets"`
	Internal      bool     `json:"internal"`
	Gateways      []string `json:"gateways,omitempty"`
	HostInterface string   `json:"host_interface,omitempty"`
	IsLiteNAS     bool     `json:"is_lite_nas"`
}

// NewDockerNetworksBody maps the Docker inventory into gateway DTOs.
func NewDockerNetworksBody(inventory contract.NetworksResponse) DockerNetworksBody {
	data := make([]DockerNetwork, 0, len(inventory.Networks))
	for _, item := range inventory.Networks {
		data = append(data, DockerNetwork(item))
	}
	return DockerNetworksBody{ResponseMeta: dto.ResponseMeta{Success: true, Timestamp: time.Now()}, Data: data, HostInterfaces: inventory.HostInterfaces}
}
