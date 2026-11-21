package controllers

import (
	"context"
	"log/slog"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/dto/management"
	"lite-nas/services/web-gateway/services"
	contract "lite-nas/shared/contracts/usersmanager"
)

// UsersManagementController maps authorized HTTP requests to account RPCs.
type UsersManagementController struct {
	service services.UsersManagementService
}

// NewUsersManagementController constructs the gateway controller.
func NewUsersManagementController(service services.UsersManagementService) UsersManagementController {
	return UsersManagementController{service: service}
}

// List returns local users and groups.
func (c UsersManagementController) List(ctx context.Context, _ *management.ListInput) (*management.UsersListOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	inventory, err := c.service.List(ctx, token)
	if err != nil {
		slog.Error("users inventory failed", "error", err)
		return nil, huma.Error502BadGateway("failed to list host accounts")
	}
	return &management.UsersListOutput{Body: management.NewUsersListBody(inventory)}, nil
}

// Create creates a regular local account with its preset and initial password.
func (c UsersManagementController) Create(ctx context.Context, input *management.UserCreateInput) (*management.ManagementActionOutput, error) {
	if input.Body.Name == "root" {
		return nil, huma.Error422UnprocessableEntity("root is a system account")
	}
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	request := contract.CreateRequest{AccessToken: token, Name: input.Body.Name, FullName: input.Body.FullName, Preset: input.Body.Preset, Password: input.Body.Password}
	if err := c.service.Create(ctx, request); err != nil {
		slog.Error("user creation failed", "error", err)
		return nil, huma.Error502BadGateway("user creation failed; check whether the account was created locked")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// Remove deletes one regular account record while retaining its home.
func (c UsersManagementController) Remove(ctx context.Context, input *management.UserRemoveInput) (*management.ManagementActionOutput, error) {
	if input.Name == "root" {
		return nil, huma.Error422UnprocessableEntity("root is a system account")
	}
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.service.Remove(ctx, contract.RemoveRequest{AccessToken: token, Name: input.Name}); err != nil {
		slog.Error("user removal failed", "error", err)
		return nil, huma.Error502BadGateway("user removal failed")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// Groups replaces one regular account's supplementary group memberships.
func (c UsersManagementController) Groups(ctx context.Context, input *management.UserGroupsInput) (*management.ManagementActionOutput, error) {
	if input.Name == "root" {
		return nil, huma.Error422UnprocessableEntity("root is a system account")
	}
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.service.Groups(ctx, contract.GroupsRequest{AccessToken: token, Name: input.Name, Groups: input.Body.Groups}); err != nil {
		slog.Error("user groups update failed", "error", err)
		return nil, huma.Error502BadGateway("user groups update failed")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// Password changes one regular account password through host PAM.
func (c UsersManagementController) Password(ctx context.Context, input *management.UserPasswordInput) (*management.ManagementActionOutput, error) {
	if input.Name == "root" {
		return nil, huma.Error422UnprocessableEntity("root is a system account")
	}
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.service.Password(ctx, contract.PasswordRequest{AccessToken: token, Name: input.Name, Password: input.Body.Password}); err != nil {
		slog.Error("user password update failed", "error", err)
		return nil, huma.Error502BadGateway("password did not satisfy host PAM policy")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}
