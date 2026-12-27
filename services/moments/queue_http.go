package main

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/shared/browserauth"
	momentscontract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/roleauth"
)

// queueHTTPInput accepts the existing Moments access cookie or bearer header.
type queueHTTPInput struct {
	Authorization string `header:"Authorization"`
	AccessToken   string `cookie:"lite-nas-at"`
}

// queueHTTPListOutput preserves the data envelope consumed by the Moments app.
type queueHTTPListOutput struct {
	Body struct {
		Data momentscontract.QueueListResponse `json:"data"`
	}
}

// queueHTTPClearOutput wraps the count of pending tasks removed by an administrator.
type queueHTTPClearOutput struct {
	Body struct {
		Data momentscontract.QueueClearResponse `json:"data"`
	}
}

// queueHTTPController serves the queue on the same Moments origin as its browser app.
type queueHTTPController struct {
	auth  browserauth.AuthService
	scans *scanManager
}

// list returns pending and running tasks in the existing browser queue envelope.
func (c queueHTTPController) list(ctx context.Context, input *queueHTTPInput) (*queueHTTPListOutput, error) {
	user, err := (galleryController{auth: c.auth}).userID(GalleryAuth{
		Authorization: input.Authorization,
		AccessToken:   input.AccessToken,
	})
	if err != nil {
		return nil, err
	}
	output := &queueHTTPListOutput{}
	queue, err := c.scans.listQueue(ctx, user)
	if err != nil {
		return nil, huma.Error500InternalServerError("task queue lookup failed")
	}
	output.Body.Data = queue
	return output, nil
}

// clear removes pending tasks while leaving an active task running.
func (c queueHTTPController) clear(_ context.Context, input *queueHTTPInput) (*queueHTTPClearOutput, error) {
	session, err := c.auth.Me(time.Now(), accessToken(input.Authorization, input.AccessToken))
	if err != nil {
		return nil, authError(err)
	}
	if !roleauth.MatchesRequirement(session.Roles, roleauth.RequirementAdministrator) {
		return nil, huma.Error403Forbidden("administrator role required")
	}
	output := &queueHTTPClearOutput{}
	output.Body.Data = c.scans.clearQueue()
	return output, nil
}

// mountQueueHTTPRoutes registers authenticated reads and administrator-only clearing on Moments.
func mountQueueHTTPRoutes(api huma.API, auth browserauth.AuthService, scans *scanManager) {
	queue := taggedAPI(api, "moments-queue")
	huma.Get(queue, "/api/moments/queue", queueHTTPController{auth: auth, scans: scans}.list)
	huma.Delete(queue, "/api/moments/queue", queueHTTPController{auth: auth, scans: scans}.clear)
}
