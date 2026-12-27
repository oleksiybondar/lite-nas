// Package dockermanager defines authenticated Docker inventory and control RPCs.
package dockermanager

const (
	ContainersSubject      = "docker-manager.rpc.containers"
	ImagesSubject          = "docker-manager.rpc.images"
	StartSubject           = "docker-manager.rpc.start"
	StopSubject            = "docker-manager.rpc.stop"
	RemoveSubject          = "docker-manager.rpc.remove"
	DeleteImageSubject     = "docker-manager.rpc.delete-image"
	PruneContainersSubject = "docker-manager.rpc.prune-containers"
	PruneImagesSubject     = "docker-manager.rpc.prune-images"
	NetworksSubject        = "docker-manager.rpc.networks"
	PruneNetworksSubject   = "docker-manager.rpc.prune-networks"
	CreateSubject          = "docker-manager.rpc.create"
)

// ListRequest authenticates an inventory request.
type ListRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

// ActionRequest identifies one Docker object by its full hexadecimal ID.
type ActionRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
	ID          string `json:"id" validate:"required,max=71"`
}

// PortMapping publishes one container TCP or UDP port on the host.
type PortMapping struct {
	Host      uint16 `json:"host" validate:"required"`
	Container uint16 `json:"container" validate:"required"`
	Protocol  string `json:"protocol" validate:"required,oneof=tcp udp"`
}

// BindMount maps a host path or named volume into a container.
type BindMount struct {
	Source   string `json:"source" validate:"required,max=255"`
	Target   string `json:"target" validate:"required,max=255"`
	ReadOnly bool   `json:"read_only"`
}

// CreateRequest describes a new detached container and authenticates the request.
type CreateRequest struct {
	AccessToken   string        `json:"access_token" validate:"required,max=8192"`
	Image         string        `json:"image" validate:"required,max=255"`
	Name          string        `json:"name" validate:"omitempty,max=128"`
	Command       []string      `json:"command" validate:"max=32,dive,required,max=1024"`
	Environment   []string      `json:"environment" validate:"max=64,dive,required,max=4096"`
	Ports         []PortMapping `json:"ports" validate:"max=32,dive"`
	Mounts        []BindMount   `json:"mounts" validate:"max=32,dive"`
	RestartPolicy string        `json:"restart_policy" validate:"required,oneof=no always unless-stopped on-failure"`
	Interactive   bool          `json:"interactive"`
}

// NetworkAttachment describes one container endpoint, or an image's distinct observed endpoint.
type NetworkAttachment struct {
	NetworkID string `json:"network_id"`
	Name      string `json:"name"`
	IPv4      string `json:"ipv4,omitempty"`
	IPv6      string `json:"ipv6,omitempty"`
}

// Container describes a running or stopped Docker container.
type Container struct {
	ID          string              `json:"id"`
	Names       []string            `json:"names"`
	Image       string              `json:"image"`
	ImageID     string              `json:"image_id"`
	State       string              `json:"state"`
	Status      string              `json:"status"`
	IsLiteNAS   bool                `json:"is_lite_nas"`
	Usage       *ContainerUsage     `json:"usage,omitempty"`
	Networks    []NetworkAttachment `json:"networks,omitempty"`
	NetworkMode string              `json:"network_mode,omitempty"`
}

// ContainerUsage holds measured cgroup resource usage. Missing counters are omitted.
type ContainerUsage struct {
	CPUPercent *float64 `json:"cpu_percent,omitempty"`
	RAMBytes   *uint64  `json:"ram_bytes,omitempty"`
	SwapBytes  *uint64  `json:"swap_bytes,omitempty"`
}

// Image describes an image, including untagged and intermediate images.
type Image struct {
	ID        string              `json:"id"`
	RepoTags  []string            `json:"repo_tags"`
	Size      int64               `json:"size"`
	InUse     bool                `json:"in_use"`
	IsLiteNAS bool                `json:"is_lite_nas"`
	Networks  []NetworkAttachment `json:"networks,omitempty"`
}

// ContainersResponse carries the complete container inventory.
type ContainersResponse struct {
	Containers []Container `json:"containers"`
}

// ImagesResponse carries every image returned by Docker's all-images query.
type ImagesResponse struct {
	Images []Image `json:"images"`
}

// ActionResponse confirms that Docker completed the requested action.
type ActionResponse struct {
	Completed bool `json:"completed"`
}

// Network describes a Docker network and its configured address ranges.
type Network struct {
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

// HostInterface identifies a physical interface, a Docker bridge or a configured Docker parent.
type HostInterface struct {
	Name      string   `json:"name"`
	Addresses []string `json:"addresses,omitempty"`
	Master    string   `json:"master,omitempty"`
}

// NetworksResponse carries all networks visible to the Docker daemon.
type NetworksResponse struct {
	Networks       []Network       `json:"networks"`
	HostInterfaces []HostInterface `json:"host_interfaces,omitempty"`
}
