package routes

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/middlewares"
	"lite-nas/services/web-gateway/modules"
	"lite-nas/shared/roleauth"
)

// mountManagementRouters adds documented host management routes to the shared API.
func mountManagementRouters(api huma.API, controllers modules.Controllers, authentication middlewares.AuthenticationOptions) {
	mountNetworkManagementRoutes(api, controllers.NetworkManagement, authentication)
	mountSharingRoutes(api, controllers.Sharing, authentication)
	users := huma.NewGroup(api, "/users")
	users.UseSimpleModifier(func(op *huma.Operation) { op.Tags = []string{"users-management"} })
	users.UseMiddleware(middlewares.RequireAuthentication(api, authentication))
	users.UseMiddleware(middlewares.RequireSecurity(api))
	usersController := controllers.UsersManagement
	huma.Register(users, managementOperation("users-list", http.MethodGet, "", "List host accounts", "Lists local users and groups, including system accounts."), usersController.List)
	huma.Register(users, managementOperation("users-create", http.MethodPost, "", "Create host user", "Creates a regular local user with a role preset and PAM-managed password."), usersController.Create)
	huma.Register(users, managementOperation("users-remove", http.MethodDelete, "/{name}", "Remove host user", "Removes one regular local account but retains its home directory."), usersController.Remove)
	huma.Register(users, managementOperation("users-groups", http.MethodPut, "/{name}/groups", "Update user groups", "Replaces a regular user's supplementary group memberships."), usersController.Groups)
	huma.Register(users, managementOperation("users-password", http.MethodPut, "/{name}/password", "Change user password", "Sets a regular user's password through host PAM."), usersController.Password)

	zfs := huma.NewGroup(api, "/zfs")
	zfs.UseSimpleModifier(func(op *huma.Operation) { op.Tags = []string{"zfs-management"} })
	zfs.UseMiddleware(middlewares.RequireAuthentication(api, authentication))
	zfs.UseMiddleware(middlewares.RequireAdministrator(api))
	zfsController := controllers.ZFSManagement
	huma.Register(zfs, managementOperation("zfs-list", http.MethodGet, "/items", "List ZFS objects", "Lists pools, datasets, volumes, and snapshots."), zfsController.List)
	huma.Register(zfs, managementOperation("zfs-create", http.MethodPost, "/items", "Create ZFS object", "Creates a pool, dataset, volume, or snapshot."), zfsController.Create)
	huma.Register(zfs, managementOperation("zfs-delete", http.MethodPost, "/delete", "Delete ZFS object", "Destroys one ZFS object without force or recursion."), zfsController.Delete)
	huma.Register(zfs, managementOperation("zfs-set", http.MethodPost, "/set", "Change ZFS setting", "Changes one supported ZFS property."), zfsController.Set)

	docker := huma.NewGroup(api, "/docker")
	docker.UseSimpleModifier(func(op *huma.Operation) { op.Tags = []string{"docker-management"} })
	docker.UseMiddleware(middlewares.RequireAuthentication(api, authentication))
	docker.UseMiddleware(middlewares.RequireAnyRole(api, []string{roleauth.RoleSudo, "docker"}))
	dockerController := controllers.DockerManagement
	huma.Register(docker, managementOperation("docker-containers", http.MethodGet, "/containers", "List Docker containers", "Lists running and stopped containers."), dockerController.Containers)
	huma.Register(docker, managementOperation("docker-container-create", http.MethodPost, "/containers", "Create Docker container", "Pulls a missing public image, creates a container, and starts it detached."), dockerController.Create)
	huma.Register(docker, managementOperation("docker-images", http.MethodGet, "/images", "List Docker images", "Lists all images, including untagged and intermediate images."), dockerController.Images)
	huma.Register(docker, managementOperation("docker-container-start", http.MethodPost, "/containers/{id}/start", "Start Docker container", "Starts a stopped Docker container."), dockerController.Start)
	huma.Register(docker, managementOperation("docker-container-stop", http.MethodPost, "/containers/{id}/stop", "Stop Docker container", "Stops a running Docker container."), dockerController.Stop)
	huma.Register(docker, managementOperation("docker-container-remove", http.MethodDelete, "/containers/{id}", "Remove Docker container", "Removes a stopped Docker container without force or volume deletion."), dockerController.Remove)
	huma.Register(docker, managementOperation("docker-image-delete", http.MethodDelete, "/images/{id}", "Delete Docker image", "Removes an unused Docker image without force."), dockerController.DeleteImage)
	huma.Register(docker, managementOperation("docker-containers-prune", http.MethodPost, "/containers/prune", "Clean up stopped Docker containers", "Removes stopped containers labeled for disposable cleanup without deleting volumes."), dockerController.PruneContainers)
	huma.Register(docker, managementOperation("docker-images-prune", http.MethodPost, "/images/prune", "Clean up unused Docker images", "Removes unused, untagged images with the LiteNAS ownership label."), dockerController.PruneImages)
	huma.Register(docker, managementOperation("docker-networks", http.MethodGet, "/networks", "List Docker networks", "Lists networks visible to Docker."), dockerController.Networks)
	huma.Register(docker, managementOperation("docker-networks-prune", http.MethodPost, "/networks/prune", "Clean up unused Docker networks", "Removes unused networks labeled for disposable cleanup and preserves LiteNAS deployment networks."), dockerController.PruneNetworks)

	services := huma.NewGroup(api, "/services")
	services.UseSimpleModifier(func(op *huma.Operation) { op.Tags = []string{"services-management"} })
	services.UseMiddleware(middlewares.RequireAuthentication(api, authentication))
	services.UseMiddleware(middlewares.RequireAdministrator(api))
	service := controllers.ServicesManagement
	huma.Register(services, managementOperation("services-list", http.MethodGet, "", "List system services", "Returns loaded and installed systemd system units with their load, active, enablement, and preset states. Requires an administrator-equivalent access token."), service.List)
	huma.Register(services, managementOperation("services-watchdog-targets-get", http.MethodGet, "/watchdog", "List monitored services", "Returns the Watchdog runtime-state and recovery policy for all monitored system services."), service.GetWatchdogTargets)
	huma.Register(services, managementOperation("services-watchdog-targets-update", http.MethodPut, "/watchdog", "Update monitored services", "Replaces the complete Watchdog policy, persists it on the host, and restarts Watchdog to apply it."), service.UpdateWatchdogTargets)
	huma.Register(services, managementOperation("services-start", http.MethodPost, "/{unit}/start", "Start system service", "Starts the specified systemd system service unit. The unit must have a .service suffix. Requires an administrator-equivalent access token."), service.Start)
	huma.Register(services, managementOperation("services-stop", http.MethodPost, "/{unit}/stop", "Stop system service", "Stops the specified systemd system service unit. Requires an administrator-equivalent access token."), service.Stop)
	huma.Register(services, managementOperation("services-restart", http.MethodPost, "/{unit}/restart", "Restart system service", "Restarts the specified systemd system service unit. Requires an administrator-equivalent access token."), service.Restart)
	huma.Register(services, managementOperation("services-enable", http.MethodPost, "/{unit}/enable", "Enable system service", "Enables the specified systemd system service unit at boot. Requires an administrator-equivalent access token."), service.Enable)
	huma.Register(services, managementOperation("services-disable", http.MethodPost, "/{unit}/disable", "Disable system service", "Disables the specified systemd system service unit at boot. Requires an administrator-equivalent access token."), service.Disable)

	sessions := huma.NewGroup(api, "/sessions")
	sessions.UseSimpleModifier(func(op *huma.Operation) { op.Tags = []string{"sessions-management"} })
	sessions.UseMiddleware(middlewares.RequireAuthentication(api, authentication))
	sessions.UseMiddleware(middlewares.RequireSecurity(api))
	session := controllers.SessionsManagement
	huma.Register(sessions, managementOperation("sessions-list", http.MethodGet, "", "List host sessions", "Returns current loginctl sessions with session ID, UID, and user name. Requires a security-equivalent access token."), session.List)
	huma.Register(sessions, managementOperation("sessions-terminate", http.MethodPost, "/{session}/terminate", "Terminate host session", "Terminates the specified login session, including sessions owned by other users. Requires a security-equivalent access token."), session.Terminate)
	huma.Register(sessions, managementOperation("sessions-lock", http.MethodPost, "/{session}/lock", "Lock host session", "Locks the specified login session. Requires a security-equivalent access token."), session.Lock)
	huma.Register(sessions, managementOperation("sessions-unlock", http.MethodPost, "/{session}/unlock", "Unlock host session", "Unlocks the specified login session. Requires a security-equivalent access token."), session.Unlock)

	authSessions := huma.NewGroup(api, "/auth/sessions")
	authSessions.UseSimpleModifier(func(op *huma.Operation) { op.Tags = []string{"auth-sessions-management"} })
	authSessions.UseMiddleware(middlewares.RequireAuthentication(api, authentication))
	authSessions.UseMiddleware(middlewares.RequireAdministrator(api))
	authSession := controllers.AuthSessions
	huma.Register(authSessions, managementOperation("auth-sessions-list", http.MethodGet, "", "List LiteNAS Auth sessions", "Returns active authentication sessions. Requires an administrator access token."), authSession.List)
	huma.Register(authSessions, managementOperation("auth-sessions-revoke", http.MethodPost, "/{session_id}/revoke", "Revoke LiteNAS Auth session", "Revokes the selected authentication session. Requires an administrator access token."), authSession.Revoke)
}

func managementOperation(id, method, path, summary, description string) huma.Operation {
	return huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Description: description, DefaultStatus: http.StatusOK}
}
