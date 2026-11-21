package services

import (
	"context"
	"fmt"
	"time"

	contract "lite-nas/shared/contracts/zfsmanager"
	"lite-nas/shared/messaging"
)

// ZFSManagementService exposes the ZFS manager's authorized RPC operations.
type ZFSManagementService interface {
	List(context.Context, string) ([]contract.Item, error)
	Create(context.Context, contract.CreateRequest) error
	Delete(context.Context, contract.DeleteRequest) error
	Set(context.Context, contract.SetRequest) error
}

// zfsManagementService forwards gateway requests to the dedicated worker.
type zfsManagementService struct{ client messaging.Client }

// NewZFSManagementService constructs the ZFS RPC client.
func NewZFSManagementService(client messaging.Client) ZFSManagementService {
	return zfsManagementService{client: client}
}

// List returns the host's ZFS inventory.
func (s zfsManagementService) List(ctx context.Context, token string) ([]contract.Item, error) {
	var response contract.ListResponse
	err := s.client.Request(ctx, contract.ListSubject, contract.ListRequest{AccessToken: token}, &response)
	return response.Items, err
}

// action requests one state change with an extended deadline.
func (s zfsManagementService) action(ctx context.Context, subject string, request any) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var response contract.ActionResponse
	if err := s.client.Request(ctx, subject, request, &response); err != nil {
		return err
	}
	if !response.Completed {
		return fmt.Errorf("ZFS action was not completed")
	}
	return nil
}

// Create creates one requested ZFS object.
func (s zfsManagementService) Create(ctx context.Context, request contract.CreateRequest) error {
	return s.action(ctx, contract.CreateSubject, request)
}

// Delete removes one requested ZFS object.
func (s zfsManagementService) Delete(ctx context.Context, request contract.DeleteRequest) error {
	return s.action(ctx, contract.DeleteSubject, request)
}

// Set updates one supported ZFS property.
func (s zfsManagementService) Set(ctx context.Context, request contract.SetRequest) error {
	return s.action(ctx, contract.SetSubject, request)
}
