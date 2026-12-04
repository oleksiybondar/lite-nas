package controllers

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/dto"
	"lite-nas/services/web-gateway/dto/management"
	"lite-nas/services/web-gateway/middlewares"
	"lite-nas/services/web-gateway/services"
	nfs "lite-nas/shared/contracts/nfsmanager"
	samba "lite-nas/shared/contracts/sambamanager"
	"lite-nas/shared/nfsmigration"
	"lite-nas/shared/roleauth"
)

// SharingController adapts management requests to the CIFS and NFS services.
type SharingController struct {
	Service services.SharingManagementService
}

// Samba returns the managed SMB shares and users.
func (c SharingController) Samba(ctx context.Context, _ *management.ListInput) (*management.SambaInventoryOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	response, err := c.Service.Samba(ctx, token)
	if err != nil {
		return nil, shareManagerFailure("list SMB shares")
	}
	output := &management.SambaInventoryOutput{}
	output.Body.ResponseMeta = dto.ResponseMeta{Success: true, Timestamp: time.Now()}
	output.Body.Data = management.SambaInventoryData(response)
	return output, nil
}

// NFS returns managed NFSv4 exports.
func (c SharingController) NFS(ctx context.Context, _ *management.ListInput) (*management.NFSInventoryOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	response, err := c.Service.NFS(ctx, token)
	if err != nil {
		return nil, shareManagerFailure("list NFS exports")
	}
	output := &management.NFSInventoryOutput{}
	output.Body.ResponseMeta = dto.ResponseMeta{Success: true, Timestamp: time.Now()}
	output.Body.Data = management.NFSInventoryData(response)
	return output, nil
}

// CreateShare forwards an authorized share creation request.
func (c SharingController) CreateShare(ctx context.Context, input *management.ShareCreateInput) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	body := input.Body
	if body.Guest == (len(body.Users) > 0) {
		return nil, huma.Error422UnprocessableEntity("choose either public guest access or enrolled users")
	}
	request := samba.CreateShareRequest{AccessToken: token, Share: samba.Share{Name: body.Name, Path: body.Path, ReadOnly: body.ReadOnly, Guest: body.Guest, Users: body.Users}}
	if err := c.Service.CreateShare(ctx, request); err != nil {
		return nil, shareCreationFailure("create SMB share", err)
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// EnrollUser forwards an existing account's SMB password without logging it.
func (c SharingController) EnrollUser(ctx context.Context, input *management.SambaEnrollInput) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	request := samba.EnrollUserRequest{AccessToken: token, Name: input.Body.Name, Password: input.Body.Password}
	if err := c.Service.EnrollUser(ctx, request); err != nil {
		return nil, shareManagerFailure("enroll SMB user")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// ChangeSMBPassword allows a member to set their own SMB password and an administrator to reset an enrolled account.
func (c SharingController) ChangeSMBPassword(ctx context.Context, input *management.SambaPasswordInput) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	claims, ok := middlewares.AccessClaimsFromContext(ctx)
	if !ok || claims.Login == "" {
		return nil, huma.Error401Unauthorized("missing authenticated account")
	}
	if input.Name != claims.Login && !roleauth.MatchesRequirement(claims.Roles, roleauth.RequirementAdministrator) {
		return nil, huma.Error403Forbidden("SMB password changes require the account owner or an administrator")
	}
	password := input.Body.Password
	if password == "" || utf8.RuneCountInString(password) > 256 || strings.ContainsAny(password, "\r\n\x00") {
		return nil, huma.Error422UnprocessableEntity("invalid SMB password")
	}
	request := samba.ChangePasswordRequest{AccessToken: token, Name: input.Name, Password: password}
	if err := c.Service.ChangeSMBPassword(ctx, request); err != nil {
		return nil, shareManagerFailure("change SMB password")
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// CreateExport forwards an authorized export creation request.
func (c SharingController) CreateExport(ctx context.Context, input *management.ExportCreateInput) (*management.ManagementActionOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	body := input.Body
	request := nfs.CreateExportRequest{AccessToken: token, Export: nfs.Export{Path: body.Path, Pseudo: body.Pseudo, ReadOnly: body.ReadOnly, Clients: body.Clients}}
	if err := c.Service.CreateExport(ctx, request); err != nil {
		return nil, shareCreationFailure("create NFS export", err)
	}
	return &management.ManagementActionOutput{Body: management.NewManagementActionBody()}, nil
}

// ImportLegacyNFS converts uploaded configuration in memory for administrator review.
func (c SharingController) ImportLegacyNFS(_ context.Context, input *management.LegacyNFSImportInput) (*management.LegacyNFSImportOutput, error) {
	body := input.Body
	config, notes, err := nfsmigration.Convert(body.Root, body.BindAddress, body.Exports, body.NFSConfig, nfsmigration.ExportFormat(body.ExportsFormat))
	if err != nil {
		return nil, huma.Error422UnprocessableEntity(err.Error())
	}
	output := &management.LegacyNFSImportOutput{CacheControl: "no-store"}
	output.Body.ResponseMeta = dto.ResponseMeta{Success: true, Timestamp: time.Now()}
	output.Body.Data.Config = config
	output.Body.Data.Notes = notes
	return output, nil
}

// shareCreationFailure exposes directory validation without disclosing raw manager errors.
func shareCreationFailure(operation string, err error) error {
	if errors.Is(err, services.ErrProtectedShareDirectory) {
		return huma.Error422UnprocessableEntity("Protected share directory", &huma.ErrorDetail{
			Location: "body.path",
			Message:  "This directory is protected from sharing.",
		})
	}
	if errors.Is(err, services.ErrShareDirectory) {
		return huma.Error422UnprocessableEntity("Invalid share directory", &huma.ErrorDetail{
			Location: "body.path",
			Message:  "Choose an existing directory under the mounted share root without symbolic links.",
		})
	}
	return shareManagerFailure(operation)
}

// shareManagerFailure keeps request contents and backend errors out of gateway logs and responses.
func shareManagerFailure(operation string) error {
	slog.Error("sharing manager operation failed", "operation", operation)
	return huma.Error502BadGateway("sharing manager could not " + operation)
}
