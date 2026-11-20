package main

import (
	"context"
	"time"
)

// resumeGrantJobs restarts media and caption work from its durable path grant.
func (m *scanManager) resumeGrantJobs(ctx context.Context) error {
	if err := m.cleanupFinishedPathGrants(ctx); err != nil {
		return err
	}
	rows, err := m.store.db.QueryContext(ctx, `SELECT id FROM media_scan_jobs WHERE ((kind='CAPTION' AND resume_pending=1) OR kind='MEDIA') AND (grant_token IS NOT NULL OR total_items=0) AND status IN ('PENDING','DISCOVERING','RUNNING','PAUSED') ORDER BY created_at`)
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		job, user, err := scanFromRow(m.store.db.QueryRowContext(ctx, `SELECT `+scanColumns+` FROM media_scan_jobs WHERE id=?`, id))
		if err != nil {
			return err
		}
		var deadline time.Time
		if job.Kind == "CAPTION" {
			created, parseErr := time.Parse(time.RFC3339Nano, job.CreatedAt)
			if parseErr != nil || !time.Now().Before(created.Add(captionJobLifetime)) {
				m.finish(job.ID, "FAILED", "caption job deadline expired")
				if parseErr == nil {
					deadline = captionGrantCleanupDeadline(created)
				} else {
					deadline = time.Now().Add(captionJobLifetime)
				}
				m.cleanupJobGrant(job.ID, deadline)
				continue
			}
			deadline = created.Add(captionJobLifetime)
		}
		if job.Status != "PENDING" {
			if _, err := m.store.db.ExecContext(ctx, `UPDATE media_scan_jobs SET status='PENDING',error_summary='interrupted by service restart; queued for retry' WHERE id=?`, job.ID); err != nil {
				return err
			}
			job.Status = "PENDING"
		}
		if _, err := m.enqueueTask(queuedTask{job: job, user: user, auto: job.TriggeredBy == "service", follow: job.FollowVector, resume: job.Kind == "CAPTION", deadline: deadline}); err != nil {
			return err
		}
	}
	return nil
}

// resumeCaptionJobs retains the previous startup entry point for caption-only callers.
func (m *scanManager) resumeCaptionJobs(ctx context.Context) error {
	return m.resumeGrantJobs(ctx)
}

// resumeModelJobs restores unfinished vector and translation work to the Moments-owned queue.
// Each pass recomputes stale output, so a task interrupted after a saved item can run again.
func (m *scanManager) resumeModelJobs(ctx context.Context) error {
	for _, kind := range []struct{ table, name string }{
		{"vector_scan_jobs", "VECTOR"},
		{"translation_scan_jobs", "TRANSLATION"},
	} {
		rows, err := m.store.db.QueryContext(ctx, `SELECT id FROM `+kind.table+` WHERE status IN ('PENDING','DISCOVERING','RUNNING') ORDER BY created_at`)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return err
		}
		for _, id := range ids {
			if _, err := m.store.db.ExecContext(ctx, `UPDATE `+kind.table+` SET status='PENDING',finished_at=NULL,error_summary='interrupted by service restart; queued for retry',processed_items=0,successful_items=0,failed_items=0 WHERE id=?`, id); err != nil {
				return err
			}
			job, user, err := scanFromRow(m.store.db.QueryRowContext(ctx, `SELECT `+scanColumns+` FROM `+kind.table+` WHERE id=?`, id))
			if err != nil {
				return err
			}
			job.Kind = kind.name
			if _, err := m.enqueueTask(queuedTask{job: job, user: user, auto: job.TriggeredBy == "service"}); err != nil {
				return err
			}
		}
	}
	return nil
}

// cleanupFinishedPathGrants resumes pending media and caption grant revocations.
func (m *scanManager) cleanupFinishedPathGrants(ctx context.Context) error {
	rows, err := m.store.db.QueryContext(ctx, `SELECT id,grant_token,created_at FROM media_scan_jobs WHERE grant_token IS NOT NULL AND status IN ('COMPLETED','PARTIAL','FAILED','CANCELLED')`)
	if err != nil {
		return err
	}
	type pending struct {
		id, grant string
		deadline  time.Time
	}
	var grants []pending
	for rows.Next() {
		var id, grant, createdAt string
		if err := rows.Scan(&id, &grant, &createdAt); err != nil {
			_ = rows.Close()
			return err
		}
		created, err := time.Parse(time.RFC3339Nano, createdAt)
		deadline := time.Now().Add(captionJobLifetime)
		if err == nil {
			deadline = captionGrantCleanupDeadline(created)
		}
		grants = append(grants, pending{id: id, grant: grant, deadline: deadline})
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	for _, grant := range grants {
		go m.cleanCaptionGrant(grant.id, grant.grant, grant.deadline)
	}
	return nil
}

// cleanupFinishedCaptionGrants preserves the earlier caption cleanup entry point.
func (m *scanManager) cleanupFinishedCaptionGrants(ctx context.Context) error {
	return m.cleanupFinishedPathGrants(ctx)
}

// cleanupJobGrant schedules revocation for an active job that cannot resume.
func (m *scanManager) cleanupJobGrant(jobID string, deadline time.Time) {
	grant, err := m.captionJobGrant(context.Background(), jobID)
	if err == nil {
		go m.cleanCaptionGrant(jobID, grant, deadline)
	}
}
