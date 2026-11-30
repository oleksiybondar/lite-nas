// Package moments defines the request/reply contract for Moments task queue administration.
package moments

const (
	// QueueListRPCSubject returns the in-memory queue and its currently running task.
	QueueListRPCSubject = "moments.rpc.queue.list"
	// QueueClearRPCSubject removes all pending Moments tasks without interrupting active work.
	QueueClearRPCSubject = "moments.rpc.queue.clear"
)

// QueueListRequest authenticates an administrator queue inspection request.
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
	User        string `json:"user"`
	Force       bool   `json:"force"`
	CreatedAt   string `json:"createdAt"`
}

// QueueListResponse returns pending tasks and all concurrently running tasks.
type QueueListResponse struct {
	Items   []QueueEntry `json:"items"`
	Running []QueueEntry `json:"running"`
}

// QueueClearResponse reports how many pending tasks were removed.
type QueueClearResponse struct {
	Cleared int `json:"cleared"`
}
