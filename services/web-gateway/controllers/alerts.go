package controllers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	alertsdto "lite-nas/services/web-gateway/dto/alerts"
	"lite-nas/services/web-gateway/middlewares"
	"lite-nas/services/web-gateway/services"
	"lite-nas/shared/authtoken"
	sharedloggingmanager "lite-nas/shared/loggingmanager"
	loggingmanagerdto "lite-nas/shared/loggingmanager/dto"

	"github.com/danielgtaylor/huma/v2"
)

// alertFilterValidator is configured once before concurrent requests use it.
var alertFilterValidator, alertFilterValidatorErr = sharedloggingmanager.NewInputValidator()

// AlertsController translates one alert-domain HTTP surface into backend service calls.
type AlertsController struct {
	service services.AlertsService
}

// NewSystemAlertsController creates the browser-facing controller for system alerts.
func NewSystemAlertsController(service services.AlertsService) AlertsController {
	return AlertsController{service: service}
}

// NewSecurityAlertsController creates the browser-facing controller for security alerts.
func NewSecurityAlertsController(service services.AlertsService) AlertsController {
	return AlertsController{service: service}
}

// List returns one browser-facing page of alerts from the configured domain.
func (c AlertsController) List(ctx context.Context, input *alertsdto.ListInput) (*alertsdto.ListOutput, error) {
	now := time.Now()
	request, err := extractAlertListInput(ctx, input)
	if err != nil {
		return nil, err
	}

	page, err := c.service.List(ctx, request)
	if err != nil {
		return nil, mapAlertBackendError(err, "failed to fetch alerts")
	}

	return &alertsdto.ListOutput{
		Body: alertsdto.NewListBody(now, page.Items, newListMetadata(request.Page, request.Size, page.TotalCount)),
	}, nil
}

// ListActive returns one browser-facing page of active alerts from the configured domain.
func (c AlertsController) ListActive(ctx context.Context, input *alertsdto.ListInput) (*alertsdto.ListOutput, error) {
	now := time.Now()
	request, err := extractAlertListInput(ctx, input)
	if err != nil {
		return nil, err
	}

	page, err := c.service.ListActive(ctx, request)
	if err != nil {
		return nil, mapAlertBackendError(err, "failed to fetch active alerts")
	}

	return &alertsdto.ListOutput{
		Body: alertsdto.NewListBody(now, page.Items, newListMetadata(request.Page, request.Size, page.TotalCount)),
	}, nil
}

// ListUnacknowledged returns one browser-facing page of unacknowledged alerts from the configured domain.
func (c AlertsController) ListUnacknowledged(ctx context.Context, input *alertsdto.ListInput) (*alertsdto.ListOutput, error) {
	now := time.Now()
	request, err := extractAlertListInput(ctx, input)
	if err != nil {
		return nil, err
	}

	page, err := c.service.ListUnacknowledged(ctx, request)
	if err != nil {
		return nil, mapAlertBackendError(err, "failed to fetch unacknowledged alerts")
	}

	return &alertsdto.ListOutput{
		Body: alertsdto.NewListBody(now, page.Items, newListMetadata(request.Page, request.Size, page.TotalCount)),
	}, nil
}

// Count returns the simplified count of all alerts in the configured domain.
func (c AlertsController) Count(ctx context.Context, _ *alertsdto.CountInput) (*alertsdto.CountOutput, error) {
	now := time.Now()
	request, err := extractAlertCountInput(ctx)
	if err != nil {
		return nil, err
	}

	page, err := c.service.List(ctx, request)
	if err != nil {
		return nil, mapAlertBackendError(err, "failed to fetch alerts count")
	}

	return &alertsdto.CountOutput{Body: alertsdto.NewCountBody(now, page.TotalCount)}, nil
}

// CountActive returns the simplified count of active alerts in the configured domain.
func (c AlertsController) CountActive(ctx context.Context, _ *alertsdto.CountInput) (*alertsdto.CountOutput, error) {
	now := time.Now()
	request, err := extractAlertCountInput(ctx)
	if err != nil {
		return nil, err
	}

	page, err := c.service.ListActive(ctx, request)
	if err != nil {
		return nil, mapAlertBackendError(err, "failed to fetch active alerts count")
	}

	return &alertsdto.CountOutput{Body: alertsdto.NewCountBody(now, page.TotalCount)}, nil
}

// CountUnacknowledged returns the simplified count of unacknowledged alerts in the configured domain.
func (c AlertsController) CountUnacknowledged(ctx context.Context, _ *alertsdto.CountInput) (*alertsdto.CountOutput, error) {
	now := time.Now()
	request, err := extractAlertCountInput(ctx)
	if err != nil {
		return nil, err
	}

	page, err := c.service.ListUnacknowledged(ctx, request)
	if err != nil {
		return nil, mapAlertBackendError(err, "failed to fetch unacknowledged alerts count")
	}

	return &alertsdto.CountOutput{Body: alertsdto.NewCountBody(now, page.TotalCount)}, nil
}

// Get returns one browser-facing alert detail from the configured domain.
func (c AlertsController) Get(ctx context.Context, input *alertsdto.GetInput) (*alertsdto.GetOutput, error) {
	now := time.Now()
	request, err := extractAlertGetInput(ctx, input)
	if err != nil {
		return nil, err
	}

	item, found, err := c.service.Get(ctx, request)
	if err != nil {
		return nil, mapAlertBackendError(err, "failed to fetch alert")
	}
	if !found {
		return nil, huma.Error404NotFound("alert not found")
	}

	return &alertsdto.GetOutput{Body: alertsdto.NewGetBody(now, item)}, nil
}

// GetOccurrences returns the full browser-facing occurrence history for one alert.
func (c AlertsController) GetOccurrences(ctx context.Context, input *alertsdto.OccurrencesInput) (*alertsdto.OccurrencesOutput, error) {
	now := time.Now()
	request, err := extractAlertGetInput(ctx, &alertsdto.GetInput{ID: input.ID})
	if err != nil {
		return nil, err
	}

	items, err := c.service.GetOccurrences(ctx, request)
	if err != nil {
		return nil, mapAlertBackendError(err, "failed to fetch alert occurrences")
	}

	return &alertsdto.OccurrencesOutput{Body: alertsdto.NewOccurrencesBody(now, items)}, nil
}

// Acknowledge acknowledges one alert in the configured domain.
func (c AlertsController) Acknowledge(ctx context.Context, input *alertsdto.ActionInput) (*alertsdto.ActionOutput, error) {
	now := time.Now()
	request, err := extractAlertActionInput(ctx, input)
	if err != nil {
		return nil, err
	}

	if err := c.service.Acknowledge(ctx, request); err != nil {
		return nil, mapAlertBackendError(err, "failed to acknowledge alert")
	}

	return &alertsdto.ActionOutput{Body: alertsdto.NewActionBody(now, "alert acknowledged")}, nil
}

// Mute mutes one alert in the configured domain.
func (c AlertsController) Mute(ctx context.Context, input *alertsdto.ActionInput) (*alertsdto.ActionOutput, error) {
	now := time.Now()
	request, err := extractAlertActionInput(ctx, input)
	if err != nil {
		return nil, err
	}

	if err := c.service.Mute(ctx, request); err != nil {
		return nil, mapAlertBackendError(err, "failed to mute alert")
	}

	return &alertsdto.ActionOutput{Body: alertsdto.NewActionBody(now, "alert muted")}, nil
}

func extractAlertListInput(ctx context.Context, input *alertsdto.ListInput) (services.AlertListInput, error) {
	accessToken, _, err := extractAuthenticatedAlertPrincipal(ctx)
	if err != nil {
		return services.AlertListInput{}, err
	}
	pagination := normalizeAlertPagination(input.Page, input.Size)
	filters, err := parseAlertFilters(input.Filters)
	if err != nil {
		return services.AlertListInput{}, err
	}

	return services.AlertListInput{
		AccessToken: accessToken,
		Page:        pagination.Page,
		Size:        pagination.Size,
		Filters:     filters,
	}, nil
}

// extractAlertCountInput requests only the total, with a one-row fallback on older servers.
func extractAlertCountInput(ctx context.Context) (services.AlertListInput, error) {
	accessToken, _, err := extractAuthenticatedAlertPrincipal(ctx)
	if err != nil {
		return services.AlertListInput{}, err
	}
	return services.AlertListInput{AccessToken: accessToken, Page: 1, Size: 1, CountOnly: true}, nil
}

func extractAlertGetInput(ctx context.Context, input *alertsdto.GetInput) (services.AlertGetInput, error) {
	accessToken, _, err := extractAuthenticatedAlertPrincipal(ctx)
	if err != nil {
		return services.AlertGetInput{}, err
	}

	return services.AlertGetInput{AccessToken: accessToken, ID: input.ID}, nil
}

func extractAlertActionInput(ctx context.Context, input *alertsdto.ActionInput) (services.AlertActionInput, error) {
	accessToken, claims, err := extractAuthenticatedAlertPrincipal(ctx)
	if err != nil {
		return services.AlertActionInput{}, err
	}

	return services.AlertActionInput{
		AccessToken: accessToken,
		ID:          input.ID,
		ActorLogin:  claims.Login,
	}, nil
}

func extractAuthenticatedAlertPrincipal(ctx context.Context) (string, authtoken.AccessClaims, error) {
	accessToken, ok := middlewares.AccessTokenFromContext(ctx)
	if !ok {
		return "", authtoken.AccessClaims{}, huma.Error401Unauthorized("missing or invalid access token")
	}

	claims, ok := middlewares.AccessClaimsFromContext(ctx)
	if !ok {
		return "", authtoken.AccessClaims{}, huma.Error401Unauthorized("missing or invalid access token")
	}
	if claims.Login == "" {
		return "", authtoken.AccessClaims{}, huma.Error401Unauthorized("missing or invalid access token")
	}

	return accessToken, claims, nil
}

func normalizeAlertPagination(page int, size int) services.AlertListInput {
	if page <= 0 {
		page = alertsdto.DefaultPage
	}
	if size <= 0 {
		size = alertsdto.DefaultSize
	}
	return services.AlertListInput{Page: page, Size: size}
}

func parseAlertFilters(rawFilters []string) ([]loggingmanagerdto.Filter, error) {
	if len(rawFilters) == 0 {
		return nil, nil
	}

	filters := make([]loggingmanagerdto.Filter, 0, len(rawFilters))
	for _, rawFilter := range rawFilters {
		var filter loggingmanagerdto.Filter
		if err := json.Unmarshal([]byte(rawFilter), &filter); err != nil {
			return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("invalid filters query parameter: %q must be a JSON object", rawFilter))
		}
		filters = append(filters, filter)
	}

	if alertFilterValidatorErr != nil {
		return nil, huma.Error500InternalServerError("failed to initialize alert filter validation")
	}
	if err := alertFilterValidator.Struct(loggingmanagerdto.ListEventsInput{Page: alertsdto.DefaultPage, Filters: filters}); err != nil {
		return nil, huma.Error422UnprocessableEntity("invalid filters query parameter")
	}

	return filters, nil
}

func newListMetadata(page int, size int, totalCount int) alertsdto.ListMetadata {
	totalPages := 0
	if totalCount > 0 && size > 0 {
		totalPages = (totalCount + size - 1) / size
	}

	return alertsdto.ListMetadata{
		Page:       page,
		Size:       size,
		TotalCount: totalCount,
		TotalPages: totalPages,
	}
}

func mapAlertBackendError(err error, message string) error {
	slog.Error("alert backend request failed", "operation", message, "error", err)

	if errors.Is(err, services.ErrAlertActionFailed) {
		return huma.Error502BadGateway(message)
	}

	return huma.Error502BadGateway(message)
}
