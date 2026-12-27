package controllers

import (
	"context"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/dto/management"
	"lite-nas/services/web-gateway/services"
	contract "lite-nas/shared/contracts/zfsmanager"
)

// ZFSManagementController maps administrator HTTP requests to ZFS RPCs.
type ZFSManagementController struct{ service services.ZFSManagementService }

// NewZFSManagementController constructs the gateway controller.
func NewZFSManagementController(service services.ZFSManagementService) ZFSManagementController {
	return ZFSManagementController{service: service}
}

// List returns all pools, datasets, volumes, and snapshots.
func (c ZFSManagementController) List(ctx context.Context, _ *management.ListInput) (*management.ZFSListOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	items, err := c.service.List(ctx, token)
	if err != nil {
		slog.Error("ZFS inventory failed", "error", err)
		return nil, huma.Error502BadGateway("failed to list ZFS objects")
	}
	return &management.ZFSListOutput{Body: management.NewZFSListBody(items)}, nil
}

// Create creates one pool, dataset, volume, or snapshot.
func (c ZFSManagementController) Create(ctx context.Context, input *management.ZFSCreateInput) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	request := contract.CreateRequest{AccessToken: token, Kind: input.Body.Kind, Name: input.Body.Name, Layout: input.Body.Layout, Devices: input.Body.Devices, Size: input.Body.Size, Recursive: input.Body.Recursive}
	if err := c.service.Create(ctx, request); err != nil {
		slog.Error("ZFS creation failed", "kind", request.Kind, "error", err)
		return nil, huma.Error502BadGateway("ZFS creation failed")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// Delete removes one object without recursive destruction.
func (c ZFSManagementController) Delete(ctx context.Context, input *management.ZFSDeleteInput) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	request := contract.DeleteRequest{AccessToken: token, Kind: input.Body.Kind, Name: input.Body.Name}
	if err := c.service.Delete(ctx, request); err != nil {
		slog.Error("ZFS deletion failed", "kind", request.Kind, "error", err)
		return nil, huma.Error502BadGateway("ZFS deletion failed")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// Set changes one property supported by the ZFS manager.
func (c ZFSManagementController) Set(ctx context.Context, input *management.ZFSSetInput) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	request := contract.SetRequest{AccessToken: token, Kind: input.Body.Kind, Name: input.Body.Name, Property: input.Body.Property, Value: input.Body.Value}
	if err := c.service.Set(ctx, request); err != nil {
		slog.Error("ZFS setting failed", "kind", request.Kind, "property", request.Property, "error", err)
		return nil, huma.Error502BadGateway("ZFS setting failed")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}
