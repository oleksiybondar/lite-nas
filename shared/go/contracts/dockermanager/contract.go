// Package dockermanager defines authenticated Docker inventory and control RPCs.
package dockermanager

const (
	ContainersSubject  = "docker-manager.rpc.containers"
	ImagesSubject      = "docker-manager.rpc.images"
	StartSubject       = "docker-manager.rpc.start"
	StopSubject        = "docker-manager.rpc.stop"
	RemoveSubject      = "docker-manager.rpc.remove"
	DeleteImageSubject = "docker-manager.rpc.delete-image"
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

// Container describes a running or stopped Docker container.
type Container struct {
	ID        string   `json:"id"`
	Names     []string `json:"names"`
	Image     string   `json:"image"`
	ImageID   string   `json:"image_id"`
	State     string   `json:"state"`
	Status    string   `json:"status"`
	IsLiteNAS bool     `json:"is_lite_nas"`
}

// Image describes an image, including untagged and intermediate images.
type Image struct {
	ID        string   `json:"id"`
	RepoTags  []string `json:"repo_tags"`
	Size      int64    `json:"size"`
	InUse     bool     `json:"in_use"`
	IsLiteNAS bool     `json:"is_lite_nas"`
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
