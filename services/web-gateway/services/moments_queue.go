package services

import (
	"context"

	momentscontract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/messaging"
)

// MomentsQueueService exposes the administrative Moments worker queue operations.
type MomentsQueueService interface {
	List(context.Context, string) (momentscontract.QueueListResponse, error)
	Clear(context.Context, string) (momentscontract.QueueClearResponse, error)
}

type momentsQueueService struct{ client messaging.Client }

// NewMomentsQueueService binds queue administration to the gateway NATS client.
func NewMomentsQueueService(client messaging.Client) MomentsQueueService {
	return momentsQueueService{client: client}
}

// List requests the current queue snapshot with the administrator's access token.
func (service momentsQueueService) List(ctx context.Context, token string) (momentscontract.QueueListResponse, error) {
	var response momentscontract.QueueListResponse
	err := service.client.Request(ctx, momentscontract.QueueListRPCSubject, momentscontract.QueueListRequest{AccessToken: token}, &response)
	return response, err
}

// Clear removes pending queue entries while preserving any task already running.
func (service momentsQueueService) Clear(ctx context.Context, token string) (momentscontract.QueueClearResponse, error) {
	var response momentscontract.QueueClearResponse
	err := service.client.Request(ctx, momentscontract.QueueClearRPCSubject, momentscontract.QueueClearRequest{AccessToken: token}, &response)
	return response, err
}
