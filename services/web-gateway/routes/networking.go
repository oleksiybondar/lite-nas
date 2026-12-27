package routes

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/controllers"
	"lite-nas/services/web-gateway/middlewares"
	"lite-nas/shared/roleauth"
)

// mountNetworkManagementRoutes exposes live routes and UFW management to sudo operators.
func mountNetworkManagementRoutes(api huma.API, c controllers.NetworkManagementController, auth middlewares.AuthenticationOptions) {
	network := huma.NewGroup(api)
	network.UseSimpleModifier(func(op *huma.Operation) { op.Tags = []string{"network-management"} })
	network.UseMiddleware(middlewares.RequireAuthentication(api, auth))
	network.UseMiddleware(middlewares.RequireAnyRole(api, []string{roleauth.RoleSudo}))
	huma.Register(network, managementOperation("network-routes-list", http.MethodGet, "/networking/routes", "List IP routes", "Lists IPv4 and IPv6 routes in the main routing table."), c.ListRoutes)
	huma.Register(network, managementOperation("network-routes-change", http.MethodPost, "/networking/routes", "Change an IP route", "Adds or deletes a static route in the live routing table."), c.ChangeRoute)
	huma.Register(network, managementOperation("firewall-rules-list", http.MethodGet, "/firewall/rules", "List firewall rules", "Returns UFW status and configured rules."), c.ListFirewall)
	huma.Register(network, managementOperation("firewall-rules-change", http.MethodPost, "/firewall/rules", "Change a firewall rule", "Adds or deletes an inbound TCP or UDP rule."), c.ChangeFirewall)
}
