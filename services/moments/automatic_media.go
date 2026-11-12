package main

import (
	"context"
	"errors"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

// automaticMediaToken keeps File Service reads bound to the Moments system user.
func (m *scanManager) automaticMediaToken(ctx context.Context) (string, error) {
	if m.tokens == nil {
		return "", errors.New("Moments service token unavailable")
	}
	token, expires, err := m.tokens.Token()
	if err != nil {
		if err := m.tokens.Login(ctx); err != nil {
			return "", err
		}
	} else if time.Until(expires) < 5*time.Minute {
		if err := m.tokens.Refresh(ctx); err != nil {
			return "", err
		}
	} else {
		return token, nil
	}
	token, _, err = m.tokens.Token()
	return token, err
}

// startAutomaticMedia reserves the idle worker and records a visible media job.
func (m *scanManager) startAutomaticMedia(ctx context.Context, galleryID, owner string) (scanJob, error) {
	token, err := m.automaticMediaToken(ctx)
	if err != nil {
		return scanJob{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.active) > 0 {
		return scanJob{}, huma.Error409Conflict("another gallery job is active")
	}
	select {
	case m.seats <- struct{}{}:
	default:
		return scanJob{}, huma.Error429TooManyRequests("scan capacity reached")
	}
	workerCtx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	job := scanJob{ID: uuid.NewString(), GalleryID: galleryID, Kind: "MEDIA", Status: "PENDING", CreatedAt: timestamp()}
	if _, err := m.store.db.Exec(`INSERT INTO media_scan_jobs(id,gallery_id,requested_by,kind,status,created_at) VALUES(?,?,?,?,?,?)`, job.ID, galleryID, owner, job.Kind, job.Status, job.CreatedAt); err != nil {
		cancel()
		<-m.seats
		return scanJob{}, err
	}
	m.active[galleryID] = &activeScan{jobID: job.ID, kind: job.Kind, token: token, automatic: true, cancel: cancel}
	go m.run(workerCtx, job, owner, true)
	return job, nil
}
