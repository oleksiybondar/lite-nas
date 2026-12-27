// Package moments defines the request/reply contract for Moments task queue operations.
package moments

const (
	// QueueListRPCSubject returns pending and running tasks for galleries readable by the caller.
	QueueListRPCSubject = "moments.rpc.queue.list"
	// QueueClearRPCSubject removes all pending Moments tasks without interrupting active work.
	QueueClearRPCSubject = "moments.rpc.queue.clear"
)

// QueueListRequest authenticates the caller for queue inspection.
type QueueListRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

// QueueClearRequest authenticates an administrator request to clear pending work.
type QueueClearRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

// QueueEntry exposes queue scheduling information without worker credentials.
type QueueEntry struct {
	ID          string `json:"id"`
	GalleryID   string `json:"galleryId"`
	GalleryName string `json:"galleryName"`
	Type        string `json:"type"`
	// Worker identifies the owning auxiliary worker: captions, vectors, translate, or media.
	Worker    string `json:"worker"`
	User      string `json:"user"`
	Force     bool   `json:"force"`
	CreatedAt string `json:"createdAt"`
}

// QueueListResponse returns pending and running tasks within the caller's gallery access.
type QueueListResponse struct {
	Items   []QueueEntry `json:"items"`
	Running []QueueEntry `json:"running"`
}

// QueueClearResponse reports how many pending tasks were removed.
type QueueClearResponse struct {
	Cleared int `json:"cleared"`
}
