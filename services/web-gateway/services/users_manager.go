package services

import (
	"context"
	"fmt"
	"time"

	contract "lite-nas/shared/contracts/usersmanager"
	"lite-nas/shared/messaging"
)

// UsersManagementService exposes authorized local account RPC operations.
type UsersManagementService interface {
	List(context.Context, string) (contract.ListResponse, error)
	Create(context.Context, contract.CreateRequest) error
	Remove(context.Context, contract.RemoveRequest) error
	Groups(context.Context, contract.GroupsRequest) error
	Password(context.Context, contract.PasswordRequest) error
}

// usersManagementService forwards account requests to the dedicated worker.
type usersManagementService struct{ client messaging.Client }

// NewUsersManagementService constructs the account RPC client.
func NewUsersManagementService(client messaging.Client) UsersManagementService {
	return usersManagementService{client: client}
}

// List returns local host accounts and groups.
func (s usersManagementService) List(ctx context.Context, token string) (contract.ListResponse, error) {
	var response contract.ListResponse
	err := s.client.Request(ctx, contract.ListSubject, contract.ListRequest{AccessToken: token}, &response)
	return response, err
}

func (s usersManagementService) action(ctx context.Context, subject string, request any) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	var response contract.ActionResponse
	if err := s.client.Request(ctx, subject, request, &response); err != nil {
		return err
	}
	if !response.Completed {
		return fmt.Errorf("account action was not completed")
	}
	return nil
}

// Create requests one regular host account.
func (s usersManagementService) Create(ctx context.Context, request contract.CreateRequest) error {
	return s.action(ctx, contract.CreateSubject, request)
}

// Remove removes one regular host account without deleting its home.
func (s usersManagementService) Remove(ctx context.Context, request contract.RemoveRequest) error {
	return s.action(ctx, contract.RemoveSubject, request)
}

// Groups replaces one account's supplementary memberships.
func (s usersManagementService) Groups(ctx context.Context, request contract.GroupsRequest) error {
	return s.action(ctx, contract.GroupsSubject, request)
}

// Password changes one account password through PAM.
func (s usersManagementService) Password(ctx context.Context, request contract.PasswordRequest) error {
	return s.action(ctx, contract.PasswordSubject, request)
}
