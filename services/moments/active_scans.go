package main

import (
	"context"
	"database/sql"
	"sort"

	"github.com/danielgtaylor/huma/v2"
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

// listActiveScans reports live process jobs and renews the caller's manual scans.
func (c galleryController) listActiveScans(ctx context.Context, input *activeScansInput) (*activeScansOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	c.scans.mu.Lock()
	type runningJob struct {
		galleryID string
		scan      activeScan
	}
	active := make([]runningJob, 0, len(c.scans.active))
	for galleryID, job := range c.scans.active {
		active = append(active, runningJob{galleryID: galleryID, scan: *job})
	}
	c.scans.mu.Unlock()
	output := &activeScansOutput{}
	output.Body.Items = []activeScanInfo{}
	for _, running := range active {
		var name string
		if err := c.store.db.QueryRowContext(ctx, `SELECT name FROM galleries WHERE id=? AND owner_id=?`, running.galleryID, user).Scan(&name); err != nil {
			if err == sql.ErrNoRows {
				continue
			}
			return nil, huma.Error500InternalServerError("active scan lookup failed")
		}
		job, err := c.lookupScan(ctx, running.scan.jobID, user)
		if err != nil {
			return nil, huma.Error500InternalServerError("active scan lookup failed")
		}
		if job.Status != "PENDING" && job.Status != "DISCOVERING" && job.Status != "RUNNING" {
			continue
		}
		if !running.scan.automatic {
			c.scans.renew(job.GalleryID, job.ID, accessToken(input.Authorization, input.AccessToken))
		}
		output.Body.Items = append(output.Body.Items, activeScanInfo{GalleryName: name, Scan: job})
	}
	sort.Slice(output.Body.Items, func(i, j int) bool { return output.Body.Items[i].Scan.CreatedAt < output.Body.Items[j].Scan.CreatedAt })
	return output, nil
}
