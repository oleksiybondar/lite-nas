package main

import (
	"context"
	"net/http"
	"sort"
)

// activeScansInput authenticates a user-wide scan status read.
type activeScansInput struct{ GalleryAuth }

// activeScanInfo identifies the gallery for one in-flight job.
type activeScanInfo struct {
	GalleryName string  `json:"galleryName"`
	Scan        scanJob `json:"scan"`
}

// activeScansOutput returns only currently running jobs owned by the caller.
type activeScansOutput struct {
	Body struct {
		Items []activeScanInfo `json:"items"`
	}
}

// listActiveScans reports live process jobs to the authenticated owner.
func (c galleryController) listActiveScans(ctx context.Context, input *activeScansInput) (*activeScansOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	c.scans.mu.Lock()
	active := make([]activeScan, 0, len(c.scans.active))
	for _, job := range c.scans.active {
		active = append(active, *job)
	}
	c.scans.mu.Unlock()
	output := &activeScansOutput{}
	output.Body.Items = []activeScanInfo{}
	for _, running := range active {
		job, err := c.lookupScan(ctx, running.jobID, user)
		if status, ok := err.(interface{ GetStatus() int }); ok && status.GetStatus() == http.StatusNotFound {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := c.authorizeScanRequester(ctx, job, user); err != nil {
			continue
		}
		gallery, err := c.visibleGallery(ctx, job.GalleryID, user)
		if err != nil {
			continue
		}
		if job.Status != "PENDING" && job.Status != "DISCOVERING" && job.Status != "RUNNING" {
			continue
		}
		if !running.automatic {
			c.scans.renew(job.GalleryID, job.ID, accessToken(input.Authorization, input.AccessToken))
		}
		output.Body.Items = append(output.Body.Items, activeScanInfo{GalleryName: gallery.Name, Scan: job})
	}
	sort.Slice(output.Body.Items, func(i, j int) bool { return output.Body.Items[i].Scan.CreatedAt < output.Body.Items[j].Scan.CreatedAt })
	return output, nil
}
