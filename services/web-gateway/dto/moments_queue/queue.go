// Package moments_queue contains browser-facing DTOs for Moments queue administration.
package moments_queue

import (
	"time"

	"lite-nas/services/web-gateway/dto"
	momentscontract "lite-nas/shared/contracts/moments"
)

// EmptyInput represents a bodyless queue management request.
type EmptyInput struct{}

// ListOutput wraps the queue snapshot in the standard gateway response metadata.
type ListOutput struct{ Body MomentsQueueListBody }

// MomentsQueueListBody carries response metadata and the in-memory task queue,
// including gallery names for readable task descriptions.
type MomentsQueueListBody struct {
	dto.ResponseMeta
	Data momentscontract.QueueListResponse `json:"data"`
}

// ClearOutput wraps the number of removed pending tasks.
type ClearOutput struct{ Body ClearBody }

// ClearBody carries response metadata and the clear result.
type ClearBody struct {
	dto.ResponseMeta
	Data momentscontract.QueueClearResponse `json:"data"`
}

// NewListOutput constructs the standard HTTP envelope for a queue snapshot.
func NewListOutput(data momentscontract.QueueListResponse) *ListOutput {
	return &ListOutput{Body: MomentsQueueListBody{ResponseMeta: dto.ResponseMeta{Success: true, Timestamp: time.Now()}, Data: data}}
}

// NewClearOutput constructs the standard HTTP envelope for a completed clear request.
func NewClearOutput(data momentscontract.QueueClearResponse) *ClearOutput {
	return &ClearOutput{Body: ClearBody{ResponseMeta: dto.ResponseMeta{Success: true, Timestamp: time.Now()}, Data: data}}
}
