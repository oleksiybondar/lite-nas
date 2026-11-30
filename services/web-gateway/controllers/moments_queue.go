package controllers

import (
	"context"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	queuedto "lite-nas/services/web-gateway/dto/moments_queue"
	"lite-nas/services/web-gateway/services"
)

// MomentsQueueController adapts administrator HTTP requests to Moments queue RPCs.
type MomentsQueueController struct{ service services.MomentsQueueService }

// NewMomentsQueueController binds the gateway Moments queue service.
func NewMomentsQueueController(service services.MomentsQueueService) MomentsQueueController {
	return MomentsQueueController{service: service}
}

// List returns pending and running queue entries without credential material.
func (controller MomentsQueueController) List(ctx context.Context, _ *queuedto.EmptyInput) (*queuedto.ListOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	result, err := controller.service.List(ctx, token)
	if err != nil {
		slog.Error("Moments queue list RPC failed", "error", err)
		return nil, huma.Error502BadGateway("failed to read Moments task queue")
	}
	return queuedto.NewListOutput(result), nil
}

// Clear removes pending queue entries and leaves the active task untouched.
func (controller MomentsQueueController) Clear(ctx context.Context, _ *queuedto.EmptyInput) (*queuedto.ClearOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	result, err := controller.service.Clear(ctx, token)
	if err != nil {
		slog.Error("Moments queue clear RPC failed", "error", err)
		return nil, huma.Error502BadGateway("failed to clear Moments task queue")
	}
	return queuedto.NewClearOutput(result), nil
}
