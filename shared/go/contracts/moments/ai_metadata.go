// Package moments defines the authenticated AI metadata cleanup RPC contract.
package moments

const (
	// AIMetadataCleanupRPCSubject removes all persisted model-generated metadata.
	AIMetadataCleanupRPCSubject = "moments.rpc.ai-metadata.cleanup"
)

// AIMetadataCleanupRequest authenticates an administrator metadata cleanup request.
type AIMetadataCleanupRequest struct {
	AccessToken string `json:"access_token" validate:"required,max=8192"`
}

// AIMetadataCleanupResponse reports the number of generated metadata records removed.
type AIMetadataCleanupResponse struct {
	Deleted int `json:"deleted"`
}
