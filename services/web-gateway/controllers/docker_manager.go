package controllers

import (
	"context"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/dto/management"
	"lite-nas/services/web-gateway/services"
)

// DockerManagementController maps authorized HTTP calls to Docker manager RPCs.
type DockerManagementController struct {
	service services.DockerManagementService
}

// NewDockerManagementController constructs the Docker gateway controller.
func NewDockerManagementController(service services.DockerManagementService) DockerManagementController {
	return DockerManagementController{service: service}
}

// Containers returns running and stopped containers.
func (c DockerManagementController) Containers(ctx context.Context, _ *management.ListInput) (*management.DockerContainersOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	items, err := c.service.Containers(ctx, token)
	if err != nil {
		slog.Error("Docker container inventory failed", "error", err)
		return nil, huma.Error502BadGateway("failed to list Docker containers")
	}
	return &management.DockerContainersOutput{Body: management.NewDockerContainersBody(items)}, nil
}

// Images returns all Docker images, including hidden images.
func (c DockerManagementController) Images(ctx context.Context, _ *management.ListInput) (*management.DockerImagesOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	items, err := c.service.Images(ctx, token)
	if err != nil {
		slog.Error("Docker image inventory failed", "error", err)
		return nil, huma.Error502BadGateway("failed to list Docker images")
	}
	return &management.DockerImagesOutput{Body: management.NewDockerImagesBody(items)}, nil
}

// containerAction executes one validated Docker container action.
func (c DockerManagementController) containerAction(ctx context.Context, id, action string) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.service.Action(ctx, token, id, action); err != nil {
		slog.Error("Docker container action failed", "action", action, "id", id, "error", err)
		return nil, huma.Error502BadGateway("Docker container action failed")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// Start starts one stopped container.
func (c DockerManagementController) Start(ctx context.Context, input *management.DockerContainerInput) (*management.ManagementActionOutput, error) {
	return c.containerAction(ctx, input.ID, "start")
}

// Stop stops one running container.
func (c DockerManagementController) Stop(ctx context.Context, input *management.DockerContainerInput) (*management.ManagementActionOutput, error) {
	return c.containerAction(ctx, input.ID, "stop")
}

// Remove removes one stopped container without force or volume deletion.
func (c DockerManagementController) Remove(ctx context.Context, input *management.DockerContainerInput) (*management.ManagementActionOutput, error) {
	return c.containerAction(ctx, input.ID, "remove")
}

// DeleteImage removes an image without force or parent pruning.
func (c DockerManagementController) DeleteImage(ctx context.Context, input *management.DockerImageInput) (*management.ManagementActionOutput, error) {
	return c.containerAction(ctx, input.ID, "delete-image")
}
