package main

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"lite-nas/shared/workers"
)

// startAutomaticSearch reconciles incomplete gallery processing at startup and every three hours.
func (m *scanManager) startAutomaticSearch(ctx context.Context) error {
	// Populate the background queue as soon as the service is ready; the
	// polling worker's first tick otherwise arrives only after the interval.
	if err := m.processAutomaticSearch(ctx); err != nil {
		slog.Warn("initial automatic Moments search processing failed", "error", err)
	}

	// The timer owns this one-slot tick channel; a long scan coalesces later ticks.
	// Neither worker closes it, and cancellation stops both workers.
	timer, ticks, err := workers.NewPollingTimerWorker(3*time.Hour, 1)
	if err != nil {
		return err
	}
	timer.Start(ctx)
	workers.NewBaseWorker(func(ctx context.Context) {
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticks:
				if err := m.processAutomaticSearch(ctx); err != nil {
					slog.Warn("automatic Moments search processing failed", "error", err)
				}
			}
		}
	}).Start(ctx)
	return nil
}

// processAutomaticSearch queues enabled work for every gallery without waiting for execution.
func (m *scanManager) processAutomaticSearch(ctx context.Context) error {
	rows, err := m.store.db.QueryContext(ctx, `SELECT id,owner_id FROM galleries ORDER BY id`)
	if err != nil {
		return err
	}
	type gallery struct{ id, owner string }
	var galleries []gallery
	for rows.Next() {
		var item gallery
		if err := rows.Scan(&item.id, &item.owner); err != nil {
			_ = rows.Close()
			return err
		}
		galleries = append(galleries, item)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	for _, item := range galleries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var galleryType string
		if err := m.store.db.QueryRowContext(ctx, `SELECT type FROM galleries WHERE id=?`, item.id).Scan(&galleryType); err != nil {
			slog.Warn("automatic Moments gallery lookup failed", "gallery_id", item.id, "error", err)
			continue
		}
		if galleryType == "ALBUM" && m.automaticMedia && m.places.permitsMediaProcessor() {
			_, err := m.startAutomaticMedia(ctx, item.id, item.owner)
			if err != nil {
				slog.Warn("automatic Moments media scheduling failed", "gallery_id", item.id, "error", err)
			}
		}
		if galleryType == "ALBUM" && m.automaticCaptions && m.places != nil &&
			m.places.captionScript != "" && m.places.permitsModel("CAPTION") {
			paths, err := m.captionPaths(ctx, item.id, false)
			if err != nil {
				slog.Warn("automatic Moments caption candidates unavailable", "gallery_id", item.id, "error", err)
			}
			if err == nil && len(paths) > 0 && len(paths) <= 10000 {
				if _, err := m.startAutomaticCaption(item.id, item.owner, false); err != nil {
					slog.Warn("automatic Moments caption scheduling failed", "gallery_id", item.id, "error", err)
				}
			}
		}
		if m.automaticTranslations && m.places.permitsModel("TRANSLATION") && m.places != nil && m.places.messaging != nil {
			if _, err := m.startTranslation(item.id, item.owner, "service", false); err != nil {
				slog.Warn("automatic Moments translation scheduling failed", "gallery_id", item.id, "error", err)
			}
		}
		if m.automaticVectors && m.places.permitsModel("VECTOR") && m.places != nil && m.places.embeddingScript != "" {
			if _, err := m.startVector(item.id, item.owner, "service"); err != nil {
				slog.Warn("automatic Moments vector scheduling failed", "gallery_id", item.id, "error", err)
			}
		}
	}
	return nil
}

// waitForSearchJob lets the hourly scheduler keep a single gallery in flight.
func (m *scanManager) waitForSearchJob(ctx context.Context, job scanJob) error {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	table := "media_scan_jobs"
	if job.Kind == "VECTOR" {
		table = "vector_scan_jobs"
	}
	for {
		var status string
		if err := m.store.db.QueryRowContext(ctx, `SELECT status FROM `+table+` WHERE id=?`, job.ID).Scan(&status); err != nil {
			return err
		}
		if status == "COMPLETED" || status == "PARTIAL" || status == "FAILED" || status == "CANCELLED" {
			m.mu.Lock()
			active := m.active[job.GalleryID]
			m.mu.Unlock()
			if active == nil || active.jobID != job.ID {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// startAutomaticCaption records a service-account caption pass for one gallery.
func (m *scanManager) startAutomaticCaption(galleryID, owner string, followVector bool) (scanJob, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	job := scanJob{ID: uuid.NewString(), GalleryID: galleryID, Kind: "CAPTION", TriggeredBy: "service", FollowVector: followVector, Status: "PENDING", CreatedAt: timestamp()}
	if _, err := m.store.db.Exec(`INSERT INTO media_scan_jobs(id,gallery_id,requested_by,triggered_by,kind,force,follow_vector,status,created_at) VALUES(?,?,?,?,?,0,?,?,?)`, job.ID, galleryID, owner, job.TriggeredBy, job.Kind, followVector, job.Status, job.CreatedAt); err != nil {
		return scanJob{}, err
	}
	gallery, err := m.store.galleryByID(ctx, galleryID)
	if err != nil {
		_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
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
	candidates, err := m.captionPaths(ctx, galleryID, false)
	if err != nil {
		_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
		return scanJob{}, err
	}
	allowed := make(map[string]bool, len(paths))
	for _, path := range paths {
		allowed[path] = true
	}
	paths = paths[:0]
	for _, path := range candidates {
		if allowed[path] {
			paths = append(paths, path)
		}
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
	return m.enqueueTask(queuedTask{job: job, user: owner, auto: true, follow: followVector})
}
