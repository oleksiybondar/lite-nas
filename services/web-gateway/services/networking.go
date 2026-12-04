package services

import (
	"context"

	contract "lite-nas/shared/contracts/networkmanager"
	"lite-nas/shared/messaging"
)

// NetworkManagementService forwards operations to the route and firewall managers.
type NetworkManagementService struct {
	client messaging.Client
}

// NewNetworkManagementService binds the messaging client used by both managers.
func NewNetworkManagementService(client messaging.Client) NetworkManagementService {
	return NetworkManagementService{client: client}
}

// Routes requests an inventory or change from the route manager.
func (s NetworkManagementService) Routes(ctx context.Context, token string, operation contract.Operation) (contract.Response, error) {
	return s.request(ctx, contract.RoutesSubject, token, operation)
}

// Firewall requests an inventory or change from the firewall manager.
func (s NetworkManagementService) Firewall(ctx context.Context, token string, operation contract.Operation) (contract.Response, error) {
	return s.request(ctx, contract.FirewallSubject, token, operation)
}

// request waits for the selected manager to confirm the operation.
func (s NetworkManagementService) request(ctx context.Context, subject, token string, operation contract.Operation) (contract.Response, error) {
	var response contract.Response
	if err := s.client.Request(ctx, subject, contract.Request{AccessToken: token, Operation: operation}, &response); err != nil {
		return response, err
	}
	if !response.Completed {
		return response, ErrManagementActionFailed
	}
	return response, nil
}
