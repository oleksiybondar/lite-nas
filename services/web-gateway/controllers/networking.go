package controllers

import (
	"context"
	"log/slog"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/dto"
	"lite-nas/services/web-gateway/dto/management"
	"lite-nas/services/web-gateway/services"
	contract "lite-nas/shared/contracts/networkmanager"
)

// NetworkManagementController serves authorized route and firewall operations.
type NetworkManagementController struct {
	Service services.NetworkManagementService
}

// ListRoutes returns IPv4 and IPv6 routes from the main routing table.
func (c NetworkManagementController) ListRoutes(ctx context.Context, _ *management.ListInput) (*management.NetworkManagementOutput, error) {
	return networkOperation(ctx, contract.NetworkService, c.Service.Routes, contract.Operation{Kind: "list"})
}

// ChangeRoute adds or deletes the requested static route.
func (c NetworkManagementController) ChangeRoute(ctx context.Context, input *management.RouteMutationInput) (*management.NetworkManagementOutput, error) {
	route := input.Body.Route
	return networkOperation(ctx, contract.NetworkService, c.Service.Routes, contract.Operation{
		Kind:  input.Body.Kind,
		Route: &contract.Route{Destination: route.Destination, Gateway: route.Gateway, Device: route.Device, Metric: route.Metric},
	})
}

// ListFirewall returns UFW status and configured inbound rules.
func (c NetworkManagementController) ListFirewall(ctx context.Context, _ *management.ListInput) (*management.NetworkManagementOutput, error) {
	return networkOperation(ctx, contract.FirewallService, c.Service.Firewall, contract.Operation{Kind: "list"})
}

// ChangeFirewall adds or deletes the requested inbound rule.
func (c NetworkManagementController) ChangeFirewall(ctx context.Context, input *management.FirewallMutationInput) (*management.NetworkManagementOutput, error) {
	rule := input.Body.Rule
	return networkOperation(ctx, contract.FirewallService, c.Service.Firewall, contract.Operation{
		Kind: input.Body.Kind,
		Rule: &contract.Rule{Action: rule.Action, Source: rule.Source, Port: rule.Port, Protocol: rule.Protocol},
	})
}

// networkOperation forwards the authenticated token and shapes the browser response.
func networkOperation(
	ctx context.Context,
	service string,
	request func(context.Context, string, contract.Operation) (contract.Response, error),
	operation contract.Operation,
) (*management.NetworkManagementOutput, error) {
	token, err := managementToken(ctx)
	if err != nil {
		return nil, err
	}
	result, err := request(ctx, token, operation)
	if err != nil {
		slog.Error("network management operation failed", "service", service, "operation", operation.Kind)
		return nil, huma.Error502BadGateway("network management operation could not be completed")
	}
	response := &management.NetworkManagementOutput{}
	response.Body.ResponseMeta = dto.ResponseMeta{Success: true, Timestamp: time.Now()}
	response.Body.Data.Completed = result.Completed
	response.Body.Data.Output = result.Output
	response.Body.Data.FirewallStatus = result.FirewallStatus
	for _, entry := range result.Entries {
		response.Body.Data.Entries = append(response.Body.Data.Entries, management.NetworkInventoryEntry{
			Label:  entry.Label,
			Detail: entry.Detail,
			Route:  (*management.NetworkRouteOperand)(entry.Route),
			Rule:   (*management.NetworkFirewallOperand)(entry.Rule),
		})
	}
	return response, nil
}
