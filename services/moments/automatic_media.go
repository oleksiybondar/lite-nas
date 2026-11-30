package main

import (
	"context"
	"errors"
	"time"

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
			// Auth Service keeps refresh sessions in memory. A restart drops the
			// session while Moments can still hold its old token pair.
			if err := m.tokens.Login(ctx); err != nil {
				return "", err
			}
		}
	} else {
		return token, nil
	}
	token, _, err = m.tokens.Token()
	return token, err
}

// startAutomaticMedia persists an automatic album media job before queueing it.
func (m *scanManager) startAutomaticMedia(ctx context.Context, galleryID, owner string) (scanJob, error) {
	job := scanJob{ID: uuid.NewString(), GalleryID: galleryID, Kind: "MEDIA", TriggeredBy: "service", Status: "PENDING", CreatedAt: timestamp()}
	gallery, err := m.store.galleryByID(ctx, galleryID)
	if err != nil {
		return scanJob{}, err
	}
	job.SourceVersion = gallery.UpdatedAt
	if _, err := m.store.db.Exec(`INSERT INTO media_scan_jobs(id,gallery_id,requested_by,triggered_by,kind,force,source_version,status,created_at) VALUES(?,?,?,?,?,0,?,?,?)`, job.ID, galleryID, owner, job.TriggeredBy, job.Kind, job.SourceVersion, job.Status, job.CreatedAt); err != nil {
		return scanJob{}, err
	}
	token, err := m.automaticMediaToken(ctx)
	if err != nil {
		_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
		return scanJob{}, err
	}
	paths, err := m.discoverWithToken(ctx, token, job, gallery)
	if err != nil {
		_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
		return scanJob{}, err
	}
	deleted, err := m.confirmDeletedWithToken(ctx, job, paths, token)
	if err != nil {
		_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
		return scanJob{}, err
	}
	grant := ""
	if len(paths) > 0 {
		grant, err = m.issueCaptionGrant(ctx, job, token, paths)
		if err != nil {
			_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
			return scanJob{}, err
		}
	}
	if err := m.saveCaptionGrant(ctx, job, grant, paths); err != nil {
		if grant != "" {
			go m.cleanCaptionGrant(job.ID, grant, time.Now().Add(captionJobLifetime))
		}
		_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
		return scanJob{}, err
	}
	if err := m.saveDeletedPaths(ctx, job.ID, deleted); err != nil {
		if grant != "" {
			go m.cleanCaptionGrant(job.ID, grant, time.Now().Add(captionJobLifetime))
		}
		_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
		return scanJob{}, err
	}
	return m.enqueueTask(queuedTask{job: job, user: owner, auto: true})
}
