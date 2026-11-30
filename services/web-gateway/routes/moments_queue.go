package routes

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/middlewares"
	"lite-nas/services/web-gateway/modules"
)

// mountMomentsQueueRouter registers administrator-only queue inspection and clearing.
func mountMomentsQueueRouter(api huma.API, controllers modules.Controllers, authentication middlewares.AuthenticationOptions) {
	group := huma.NewGroup(api, "/moments/queue")
	group.UseSimpleModifier(func(operation *huma.Operation) { operation.Tags = []string{"moments-queue"} })
	group.UseMiddleware(middlewares.RequireAuthentication(api, authentication))
	group.UseMiddleware(middlewares.RequireAdministrator(api))
	controller := controllers.MomentsQueue
	huma.Register(group, huma.Operation{OperationID: "moments-queue-list", Method: http.MethodGet, Path: "", Summary: "List Moments background tasks", Description: "Returns pending and running Moments tasks without access or refresh tokens. Requires an administrator-equivalent access token.", DefaultStatus: http.StatusOK}, controller.List)
	huma.Register(group, huma.Operation{OperationID: "moments-queue-clear", Method: http.MethodDelete, Path: "", Summary: "Clear pending Moments background tasks", Description: "Removes pending queue entries without interrupting the running task. Requires an administrator-equivalent access token.", DefaultStatus: http.StatusOK}, controller.Clear)
}
