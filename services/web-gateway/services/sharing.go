package services

import (
	"context"
	"errors"

	nfs "lite-nas/shared/contracts/nfsmanager"
	samba "lite-nas/shared/contracts/sambamanager"
	"lite-nas/shared/messaging"
)

// ErrShareDirectory reports an invalid directory for a share or export.
var ErrShareDirectory = errors.New("invalid share directory")

// ErrProtectedShareDirectory reports a share source excluded by the host protection policy.
var ErrProtectedShareDirectory = errors.New("protected share directory")

// SharingManagementService forwards gateway calls to the protocol-specific managers.
type SharingManagementService struct{ client messaging.Client }

// NewSharingManagementService binds the manager RPC clients.
func NewSharingManagementService(client messaging.Client) SharingManagementService {
	return SharingManagementService{client: client}
}

// Samba lists managed CIFS shares and enrolled users.
func (s SharingManagementService) Samba(ctx context.Context, token string) (samba.ListResponse, error) {
	var response samba.ListResponse
	err := s.client.Request(ctx, samba.ListSubject, samba.ListRequest{AccessToken: token}, &response)
	return response, err
}

// NFS lists managed NFSv4 exports.
func (s SharingManagementService) NFS(ctx context.Context, token string) (nfs.ListResponse, error) {
	var response nfs.ListResponse
	err := s.client.Request(ctx, nfs.ListSubject, nfs.ListRequest{AccessToken: token}, &response)
	return response, err
}

// CreateShare adds an SMB share using the approved root and user policy.
func (s SharingManagementService) CreateShare(ctx context.Context, request samba.CreateShareRequest) error {
	var response samba.ActionResponse
	return s.mutation(ctx, samba.CreateShareSubject, request, &response, &response.Completed, &response.InvalidDirectory, &response.ProtectedDirectory)
}

// EnrollUser sets the SMB credential of an existing Unix user.
func (s SharingManagementService) EnrollUser(ctx context.Context, request samba.EnrollUserRequest) error {
	var response samba.ActionResponse
	return s.mutation(ctx, samba.EnrollUserSubject, request, &response, &response.Completed, &response.InvalidDirectory, &response.ProtectedDirectory)
}

// ChangeSMBPassword updates the credential of an enrolled SMB account.
func (s SharingManagementService) ChangeSMBPassword(ctx context.Context, request samba.ChangePasswordRequest) error {
	var response samba.ActionResponse
	return s.mutation(ctx, samba.ChangePasswordSubject, request, &response, &response.Completed, &response.InvalidDirectory, &response.ProtectedDirectory)
}

// CreateExport adds an NFSv4 export with an optional client allowlist.
func (s SharingManagementService) CreateExport(ctx context.Context, request nfs.CreateExportRequest) error {
	var response nfs.ActionResponse
	return s.mutation(ctx, nfs.CreateExportSubject, request, &response, &response.Completed, &response.InvalidDirectory, &response.ProtectedDirectory)
}

// mutation waits for the selected manager to confirm the change.
func (s SharingManagementService) mutation(ctx context.Context, subject string, request, response any, completed, invalidDirectory, protectedDirectory *bool) error {
	if err := s.client.Request(ctx, subject, request, response); err != nil {
		return err
	}
	if *protectedDirectory {
		return ErrProtectedShareDirectory
	}
	if *invalidDirectory {
		return ErrShareDirectory
	}
	if !*completed {
		return ErrManagementActionFailed
	}
	return nil
}
