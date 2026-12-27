package controllers

import (
	"context"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/dto/management"
	"lite-nas/services/web-gateway/services"
	contract "lite-nas/shared/contracts/dockermanager"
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

// Networks returns the Docker network inventory.
func (c DockerManagementController) Networks(ctx context.Context, _ *management.ListInput) (*management.DockerNetworksOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	items, err := c.service.Networks(ctx, token)
	if err != nil {
		slog.Error("Docker network inventory failed", "error", err)
		return nil, huma.Error502BadGateway("failed to list Docker networks")
	}
	return &management.DockerNetworksOutput{Body: management.NewDockerNetworksBody(items)}, nil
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

// prune removes Docker objects in one selected category.
func (c DockerManagementController) prune(ctx context.Context, kind string) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.service.Prune(ctx, token, kind); err != nil {
		slog.Error("Docker prune failed", "kind", kind, "error", err)
		return nil, huma.Error502BadGateway("Docker cleanup failed")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// PruneContainers removes all stopped containers without deleting volumes.
func (c DockerManagementController) PruneContainers(ctx context.Context, _ *management.ListInput) (*management.ManagementActionOutput, error) {
	return c.prune(ctx, "containers")
}

// PruneImages removes images unused by any container.
func (c DockerManagementController) PruneImages(ctx context.Context, _ *management.ListInput) (*management.ManagementActionOutput, error) {
	return c.prune(ctx, "images")
}

// PruneNetworks asks Docker to remove unused networks.
func (c DockerManagementController) PruneNetworks(ctx context.Context, _ *management.ListInput) (*management.ManagementActionOutput, error) {
	return c.prune(ctx, "networks")
}

// Create validates and starts a detached container using its selected image.
func (c DockerManagementController) Create(ctx context.Context, input *management.DockerCreateInput) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	body := input.Body
	ports := make([]contract.PortMapping, 0, len(body.Ports))
	for _, port := range body.Ports {
		ports = append(ports, contract.PortMapping{Host: port.Host, Container: port.Container, Protocol: port.Protocol})
	}
	mounts := make([]contract.BindMount, 0, len(body.Mounts))
	for _, mount := range body.Mounts {
		mounts = append(mounts, contract.BindMount{Source: mount.Source, Target: mount.Target, ReadOnly: mount.ReadOnly})
	}
	request := contract.CreateRequest{AccessToken: token, Image: body.Image, Name: body.Name, Command: body.Command, Environment: body.Environment, Ports: ports, Mounts: mounts, RestartPolicy: body.RestartPolicy, Interactive: body.Interactive}
	if err := c.service.Create(ctx, request); err != nil {
		slog.Error("Docker container creation failed", "error", err)
		return nil, huma.Error502BadGateway("Docker container creation failed")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}
