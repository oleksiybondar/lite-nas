package routes

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/services/web-gateway/controllers"
	"lite-nas/services/web-gateway/middlewares"
)

// mountSharingRoutes exposes authenticated CIFS views and administrator-only share management.
func mountSharingRoutes(api huma.API, controller controllers.SharingController, auth middlewares.AuthenticationOptions) {
	sharing := huma.NewGroup(api, "/sharing")
	sharing.UseSimpleModifier(func(op *huma.Operation) { op.Tags = []string{"sharing"} })
	sharing.UseMiddleware(middlewares.RequireAuthentication(api, auth))
	admin := huma.NewGroup(sharing, "")
	admin.UseMiddleware(middlewares.RequireAdministrator(api))
	huma.Register(sharing, managementOperation("sharing-smb-list", http.MethodGet, "/cifs", "List SMB shares", "Lists managed shares and SMB accounts visible to the signed-in user."), controller.Samba)
	huma.Register(sharing, managementOperation("sharing-smb-password", http.MethodPut, "/cifs/users/{name}/password", "Change SMB password", "Changes your SMB password or, as an administrator, resets an enrolled account."), controller.ChangeSMBPassword)
	huma.Register(admin, managementOperation("sharing-smb-create", http.MethodPost, "/cifs/shares", "Create SMB share", "Shares a directory with selected Samba users or allows public guest access."), controller.CreateShare)
	huma.Register(admin, managementOperation("sharing-smb-enroll", http.MethodPost, "/cifs/users", "Enroll SMB user", "Sets an SMB password for an existing Unix user."), controller.EnrollUser)
	huma.Register(admin, managementOperation("sharing-nfs-list", http.MethodGet, "/nfs", "List NFS exports", "Lists managed NFSv4 exports."), controller.NFS)
	migration := managementOperation("sharing-nfs-import", http.MethodPost, "/nfs/import", "Convert legacy NFS configuration", "Validates uploaded exports and NFS settings and returns a Ganesha candidate for review.")
	migration.MaxBodyBytes = 2 * 1024 * 1024
	huma.Register(admin, migration, controller.ImportLegacyNFS)
	huma.Register(admin, managementOperation("sharing-nfs-create", http.MethodPost, "/nfs/exports", "Create NFS export", "Exports a directory over NFSv4 with an optional client allowlist."), controller.CreateExport)
}
