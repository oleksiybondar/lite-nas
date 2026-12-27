package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"lite-nas/shared/workers"
)

// batchStartInput validates one owner's selected scan kinds and force choices.
type batchStartInput struct {
	GalleryAuth
	ID   string `path:"galleryId" format:"uuid"`
	Body struct {
		Media            bool `json:"media"`
		Caption          bool `json:"caption"`
		Translation      bool `json:"translation"`
		Vector           bool `json:"vector"`
		ForceCaption     bool `json:"forceCaption"`
		ForceTranslation bool `json:"forceTranslation"`
	}
}

// batchIDInput validates owner credentials and a durable batch identifier.
type batchIDInput struct {
	GalleryAuth
	ID string `path:"batchId" format:"uuid"`
}

// batchLatestInput validates one gallery before reading its newest batch.
type batchLatestInput struct {
	GalleryAuth
	ID string `path:"galleryId" format:"uuid"`
}

// batchStep exposes planned and submitted work without exposing a source grant.
type batchStep struct {
	Kind         string   `json:"kind"`
	Force        bool     `json:"force"`
	Status       string   `json:"status"`
	ErrorSummary *string  `json:"errorSummary"`
	Job          *scanJob `json:"job"`
}

// batchSnapshot is the owner-visible progress of one ordered submission.
type batchSnapshot struct {
	ID        string      `json:"id"`
	GalleryID string      `json:"galleryId"`
	Status    string      `json:"status"`
	Steps     []batchStep `json:"steps"`
}

// batchOutput wraps a submitted or polled batch.
type batchOutput struct {
	Status int
	Body   batchSnapshot
}

// startBatch stores fixed source access and submits only its first selected step.
func (c galleryController) startBatch(ctx context.Context, input *batchStartInput) (*batchOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	gallery, err := c.ownedGallery(ctx, input.ID, user)
	if err != nil {
		return nil, err
	}
	if !input.Body.Media && !input.Body.Caption && !input.Body.Translation && !input.Body.Vector {
		return nil, huma.Error422UnprocessableEntity("select at least one scan")
	}
	if input.Body.Media && !c.scans.places.permitsMediaProcessor() {
		return nil, huma.Error503ServiceUnavailable("Moments media processor is disabled")
	}
	if (input.Body.Caption && !c.scans.places.permitsModel("CAPTION")) ||
		(input.Body.Translation && !c.scans.places.permitsModel("TRANSLATION")) ||
		(input.Body.Vector && !c.scans.places.permitsModel("VECTOR")) {
		return nil, huma.Error503ServiceUnavailable("Moments AI processing is disabled")
	}
	if gallery.Type != "ALBUM" && (input.Body.Media || input.Body.Caption) {
		return nil, huma.Error422UnprocessableEntity("collections cannot scan media or captions")
	}
	if (input.Body.ForceCaption && !input.Body.Caption) || (input.Body.ForceTranslation && !input.Body.Translation) {
		return nil, huma.Error422UnprocessableEntity("force requires its scan kind")
	}
	batchID := uuid.NewString()
	created := timestamp()
	var paths []string
	if input.Body.Media || input.Body.Caption {
		paths, err = c.scans.discoverWithToken(ctx, accessToken(input.Authorization, input.AccessToken), scanJob{ID: batchID, GalleryID: gallery.ID}, gallery)
		if err != nil || len(paths) > 10000 {
			return nil, huma.Error422UnprocessableEntity("source folder is not accessible or exceeds scan limit")
		}
	}
	grant := ""
	if input.Body.Caption && len(paths) > 0 {
		grant, err = c.scans.issueCaptionGrant(ctx, scanJob{ID: batchID}, accessToken(input.Authorization, input.AccessToken), paths)
		if err != nil {
			return nil, huma.Error503ServiceUnavailable("batch source grant unavailable")
		}
	}
	committed := false
	defer func() {
		if !committed && grant != "" {
			_ = c.scans.revokeCaptionGrant(context.Background(), grant)
		}
	}()
	selected := []struct {
		kind  string
		force bool
		want  bool
	}{
		{"MEDIA", false, input.Body.Media},
		{"CAPTION", input.Body.ForceCaption, input.Body.Caption},
		{"TRANSLATION", input.Body.ForceTranslation, input.Body.Translation},
		{"VECTOR", false, input.Body.Vector},
	}
	tx, err := c.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, huma.Error500InternalServerError("batch creation failed")
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT INTO scan_batches(id,gallery_id,requested_by,created_at,grant_token,expires_at,status) VALUES(?,?,?,?,?,?,'PREPARING')`, batchID, gallery.ID, user, created, nullableGrant(grant), time.Now().Add(captionJobLifetime).UTC().Format(time.RFC3339Nano)); err != nil {
		return nil, huma.Error500InternalServerError("batch creation failed")
	}
	position := 0
	for _, step := range selected {
		if !step.want {
			continue
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO scan_batch_steps(batch_id,position,kind,force,status) VALUES(?,?,?,?,'PLANNED')`, batchID, position, step.kind, step.force); err != nil {
			return nil, huma.Error500InternalServerError("batch creation failed")
		}
		position++
	}
	for index, path := range paths {
		if _, err = tx.ExecContext(ctx, `INSERT INTO scan_batch_sources(batch_id,position,path) VALUES(?,?,?)`, batchID, index, path); err != nil {
			return nil, huma.Error500InternalServerError("batch creation failed")
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, huma.Error500InternalServerError("batch creation failed")
	}
	committed = true
	if input.Body.Media {
		job, startErr := c.scans.start(ctx, gallery, user, accessToken(input.Authorization, input.AccessToken), "MEDIA", false)
		if startErr != nil {
			_, _ = c.store.db.ExecContext(ctx, `UPDATE scan_batch_steps SET status='FAILED',error_summary='media scan could not start' WHERE batch_id=? AND kind='MEDIA'`, batchID)
		} else {
			_, _ = c.store.db.ExecContext(ctx, `UPDATE scan_batch_steps SET status='SUBMITTED',job_id=? WHERE batch_id=? AND kind='MEDIA'`, job.ID, batchID)
		}
	}
	if _, err = c.store.db.ExecContext(ctx, `UPDATE scan_batches SET status='READY' WHERE id=?`, batchID); err != nil {
		return nil, huma.Error500InternalServerError("batch creation failed")
	}
	c.scans.signalQueue()
	result, err := c.batchByID(ctx, batchID, user)
	if err != nil {
		return nil, err
	}
	return &batchOutput{Status: 202, Body: result}, nil
}

// nullableGrant keeps absent source credentials out of the SQLite value.
func nullableGrant(grant string) any {
	if grant == "" {
		return nil
	}
	return grant
}

// getBatch returns one owner's exact batch and current step jobs.
func (c galleryController) getBatch(ctx context.Context, input *batchIDInput) (*batchOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	result, err := c.batchByID(ctx, input.ID, user)
	if err != nil {
		return nil, err
	}
	return &batchOutput{Status: 200, Body: result}, nil
}

// latestBatch returns a gallery owner's most recent ordered submission.
func (c galleryController) latestBatch(ctx context.Context, input *batchLatestInput) (*batchOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	if _, err := c.ownedGallery(ctx, input.ID, user); err != nil {
		return nil, err
	}
	var id string
	err = c.store.db.QueryRowContext(ctx, `SELECT id FROM scan_batches WHERE gallery_id=? AND requested_by=? ORDER BY created_at DESC LIMIT 1`, input.ID, user).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, huma.Error404NotFound("batch not found")
	}
	if err != nil {
		return nil, huma.Error500InternalServerError("batch lookup failed")
	}
	result, err := c.batchByID(ctx, id, user)
	if err != nil {
		return nil, err
	}
	return &batchOutput{Status: 200, Body: result}, nil
}

// batchByID keeps the plan and current job state visible only to its owner.
func (c galleryController) batchByID(ctx context.Context, id, user string) (batchSnapshot, error) {
	var result batchSnapshot
	err := c.store.db.QueryRowContext(ctx, `SELECT id,gallery_id,status FROM scan_batches WHERE id=? AND requested_by=?`, id, user).Scan(&result.ID, &result.GalleryID, &result.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return result, huma.Error404NotFound("batch not found")
	}
	if err != nil {
		return result, huma.Error500InternalServerError("batch lookup failed")
	}
	rows, err := c.store.db.QueryContext(ctx, `SELECT kind,force,status,job_id,error_summary FROM scan_batch_steps WHERE batch_id=? ORDER BY position`, id)
	if err != nil {
		return result, huma.Error500InternalServerError("batch lookup failed")
	}
	result.Steps = []batchStep{}
	var jobIDs []sql.NullString
	for rows.Next() {
		var step batchStep
		var jobID sql.NullString
		var summary sql.NullString
		if err := rows.Scan(&step.Kind, &step.Force, &step.Status, &jobID, &summary); err != nil {
			return result, huma.Error500InternalServerError("batch lookup failed")
		}
		if summary.Valid {
			step.ErrorSummary = &summary.String
		}
		result.Steps = append(result.Steps, step)
		jobIDs = append(jobIDs, jobID)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return result, huma.Error500InternalServerError("batch lookup failed")
	}
	for index, jobID := range jobIDs {
		if jobID.Valid {
			job, lookupErr := c.lookupScan(ctx, jobID.String, user)
			if lookupErr == nil {
				result.Steps[index].Job = &job
			}
		}
	}
	return result, nil
}

// startBatchWorker advances durable plans independently of the browser session.
func (m *scanManager) startBatchWorker(ctx context.Context) error {
	if err := m.recoverPreparingBatches(ctx); err != nil {
		return err
	}
	workers.NewBaseWorker(func(ctx context.Context) {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			if err := m.advanceBatches(ctx); err != nil {
				slog.Warn("Moments batch advance failed", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}).Start(ctx)
	return nil
}

// recoverPreparingBatches fails submissions interrupted before the first step was recorded.
// This runs once at startup, so it cannot race a live request preparing a new batch.
func (m *scanManager) recoverPreparingBatches(ctx context.Context) error {
	rows, err := m.store.db.QueryContext(ctx, `SELECT id FROM scan_batches WHERE status='PREPARING'`)
	if err != nil {
		return err
	}
	var batches []string
	for rows.Next() {
		var batch string
		if err := rows.Scan(&batch); err != nil {
			_ = rows.Close()
			return err
		}
		batches = append(batches, batch)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	for _, batch := range batches {
		if _, err := m.store.db.ExecContext(ctx, `UPDATE scan_batch_steps SET status='FAILED',error_summary='batch submission interrupted' WHERE batch_id=? AND status='PLANNED'`, batch); err != nil {
			return err
		}
		if err := m.finishBatch(ctx, batch); err != nil {
			return err
		}
	}
	return nil
}

// advanceBatches visits each unfinished owner plan in creation order.
func (m *scanManager) advanceBatches(ctx context.Context) error {
	if err := m.cleanupBatchGrants(ctx); err != nil {
		slog.Warn("Moments batch grant cleanup failed", "error", err)
	}
	rows, err := m.store.db.QueryContext(ctx, `SELECT id FROM scan_batches WHERE status='READY' ORDER BY created_at`)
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
		if err := m.advanceBatch(ctx, id); err != nil {
			slog.Warn("Moments batch step failed", "batch_id", id, "error", err)
		}
	}
	return nil
}

// cleanupBatchGrants retries terminal claim revocation after Auth outages.
func (m *scanManager) cleanupBatchGrants(ctx context.Context) error {
	rows, err := m.store.db.QueryContext(ctx, `SELECT id,grant_token FROM scan_batches WHERE status IN ('COMPLETED','PARTIAL','FAILED') AND grant_token IS NOT NULL`)
	if err != nil {
		return err
	}
	type pending struct{ id, grant string }
	var grants []pending
	for rows.Next() {
		var item pending
		if err := rows.Scan(&item.id, &item.grant); err != nil {
			_ = rows.Close()
			return err
		}
		grants = append(grants, item)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return err
	}
	for _, item := range grants {
		if err := m.revokeCaptionGrant(ctx, item.grant); err != nil {
			return err
		}
		if _, err := m.store.db.ExecContext(ctx, `UPDATE scan_batches SET grant_token=NULL WHERE id=? AND grant_token=?`, item.id, item.grant); err != nil {
			return err
		}
	}
	return nil
}

// advanceBatch submits the next step only after its predecessor is terminal.
func (m *scanManager) advanceBatch(ctx context.Context, id string) error {
	m.batchMu.Lock()
	defer m.batchMu.Unlock()

	var galleryID, user, grant, expiry string
	if err := m.store.db.QueryRowContext(ctx, `SELECT gallery_id,requested_by,COALESCE(grant_token,''),expires_at FROM scan_batches WHERE id=?`, id).Scan(&galleryID, &user, &grant, &expiry); err != nil {
		return err
	}
	var position int
	var kind, status string
	var force bool
	var jobID sql.NullString
	err := m.store.db.QueryRowContext(ctx, `SELECT position,kind,force,status,job_id FROM scan_batch_steps WHERE batch_id=? AND status NOT IN ('COMPLETED','PARTIAL','FAILED','CANCELLED') ORDER BY position LIMIT 1`, id).Scan(&position, &kind, &force, &status, &jobID)
	if errors.Is(err, sql.ErrNoRows) {
		return m.finishBatch(ctx, id)
	}
	if err != nil {
		return err
	}
	if status == "PLANNED" && !m.places.permitsModel(kind) {
		return nil
	}
	if status == "SUBMITTED" {
		table := "media_scan_jobs"
		if kind == "VECTOR" {
			table = "vector_scan_jobs"
		} else if kind == "TRANSLATION" {
			table = "translation_scan_jobs"
		}
		var current string
		if err := m.store.db.QueryRowContext(ctx, `SELECT status FROM `+table+` WHERE id=?`, jobID.String).Scan(&current); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				_, err = m.store.db.ExecContext(ctx, `UPDATE scan_batch_steps SET status='FAILED',error_summary='submitted job no longer exists' WHERE batch_id=? AND position=?`, id, position)
			}
			return err
		}
		if current == "COMPLETED" || current == "PARTIAL" || current == "FAILED" || current == "CANCELLED" {
			_, err = m.store.db.ExecContext(ctx, `UPDATE scan_batch_steps SET status=? WHERE batch_id=? AND position=?`, current, id, position)
		}
		return err
	}
	if kind == "CAPTION" {
		deadline, parseErr := time.Parse(time.RFC3339Nano, expiry)
		if parseErr != nil || !time.Now().Before(deadline) {
			_, err = m.store.db.ExecContext(ctx, `UPDATE scan_batch_steps SET status='FAILED',error_summary='batch source claim expired' WHERE batch_id=? AND position=?`, id, position)
			return err
		}
	}
	m.mu.Lock()
	active := m.active[galleryID] != nil
	m.mu.Unlock()
	if active {
		return nil
	}
	if kind == "TRANSLATION" || kind == "VECTOR" {
		table := "translation_scan_jobs"
		if kind == "VECTOR" {
			table = "vector_scan_jobs"
		}
		var existing string
		lookupErr := m.store.db.QueryRowContext(ctx, `SELECT id FROM `+table+` WHERE gallery_id=? AND triggered_by=? ORDER BY created_at DESC LIMIT 1`, galleryID, id).Scan(&existing)
		if lookupErr == nil {
			_, err := m.store.db.ExecContext(ctx, `UPDATE scan_batch_steps SET status='SUBMITTED',job_id=? WHERE batch_id=? AND position=?`, existing, id, position)
			return err
		}
		if !errors.Is(lookupErr, sql.ErrNoRows) {
			return lookupErr
		}
	}
	var job scanJob
	switch kind {
	case "MEDIA":
		// Media needs the initiating browser credential; submit it in startBatch.
		return nil
	case "CAPTION":
		job, err = m.startBatchCaption(ctx, id, galleryID, user, grant, force)
	case "TRANSLATION":
		job, err = m.startTranslation(galleryID, user, id, force)
	case "VECTOR":
		job, err = m.startVector(galleryID, user, id)
	}
	if err != nil {
		return err
	}
	_, err = m.store.db.ExecContext(ctx, `UPDATE scan_batch_steps SET status='SUBMITTED',job_id=? WHERE batch_id=? AND position=?`, job.ID, id, position)
	return err
}

// startBatchCaption resolves candidates after the preceding media scan finishes.
func (m *scanManager) startBatchCaption(ctx context.Context, batchID, galleryID, user, grant string, force bool) (scanJob, error) {
	var existing string
	if err := m.store.db.QueryRowContext(ctx, `SELECT id FROM media_scan_jobs WHERE gallery_id=? AND kind='CAPTION' AND triggered_by=? ORDER BY created_at DESC LIMIT 1`, galleryID, batchID).Scan(&existing); err == nil {
		job, _, lookupErr := scanFromRow(m.store.db.QueryRowContext(ctx, `SELECT `+scanColumns+` FROM media_scan_jobs WHERE id=?`, existing))
		if lookupErr != nil {
			return scanJob{}, lookupErr
		}
		if job.Status == "COMPLETED" || job.Status == "PARTIAL" || job.Status == "FAILED" || job.Status == "CANCELLED" {
			return job, nil
		}
		var savedGrant sql.NullString
		if err := m.store.db.QueryRowContext(ctx, `SELECT grant_token FROM media_scan_jobs WHERE id=?`, existing).Scan(&savedGrant); err != nil {
			return scanJob{}, err
		}
		if savedGrant.Valid || grant == "" {
			return job, m.enqueueBatchCaption(job, user)
		}
		if _, err := m.store.db.ExecContext(ctx, `DELETE FROM media_scan_jobs WHERE id=?`, existing); err != nil {
			return scanJob{}, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return scanJob{}, err
	}
	rows, err := m.store.db.QueryContext(ctx, `SELECT path FROM scan_batch_sources WHERE batch_id=? ORDER BY position`, batchID)
	if err != nil {
		return scanJob{}, err
	}
	allowed := make(map[string]bool)
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			_ = rows.Close()
			return scanJob{}, err
		}
		allowed[path] = true
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return scanJob{}, err
	}
	candidates, err := m.captionPaths(ctx, galleryID, force)
	if err != nil {
		return scanJob{}, err
	}
	paths := make([]string, 0, len(candidates))
	for _, path := range candidates {
		if allowed[path] {
			paths = append(paths, path)
		}
	}
	if len(paths) > 0 && grant == "" {
		return scanJob{}, errors.New("batch source grant unavailable")
	}
	job := scanJob{ID: uuid.NewString(), GalleryID: galleryID, Kind: "CAPTION", TriggeredBy: batchID, Force: force, Status: "PENDING", CreatedAt: timestamp()}
	if _, err := m.store.db.ExecContext(ctx, `INSERT INTO media_scan_jobs(id,gallery_id,requested_by,triggered_by,kind,force,status,created_at) VALUES(?,?,?,?,?,?,?,?)`, job.ID, galleryID, user, batchID, job.Kind, force, job.Status, job.CreatedAt); err != nil {
		return scanJob{}, err
	}
	if err := m.saveCaptionGrant(ctx, job, grant, paths); err != nil {
		_, _ = m.store.db.ExecContext(ctx, `DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
		return scanJob{}, err
	}
	return job, m.enqueueBatchCaption(job, user)
}

// enqueueBatchCaption retains the shared batch grant when the queue is busy.
func (m *scanManager) enqueueBatchCaption(job scanJob, user string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, task := range m.queue {
		if task.job.ID == job.ID {
			return nil
		}
	}
	if active := m.active[job.GalleryID]; active != nil && active.jobID == job.ID {
		return nil
	}
	if len(m.queue) >= 10000 {
		return errors.New("Moments task queue is full")
	}
	m.queue = append(m.queue, queuedTask{job: job, user: user})
	m.signalQueue()
	return nil
}

// finishBatch records the aggregate result; the worker separately revokes its source claim.
func (m *scanManager) finishBatch(ctx context.Context, id string) error {
	var failed int
	if err := m.store.db.QueryRowContext(ctx, `SELECT count(*) FROM scan_batch_steps WHERE batch_id=? AND status!='COMPLETED'`, id).Scan(&failed); err != nil {
		return err
	}
	status := "COMPLETED"
	if failed > 0 {
		status = "PARTIAL"
	}
	_, err := m.store.db.ExecContext(ctx, `UPDATE scan_batches SET status=? WHERE id=?`, status, id)
	return err
}

// mountBatchRoutes exposes durable owner submissions and exact status reads.
func mountBatchRoutes(api huma.API, c galleryController) {
	api = taggedAPI(api, "scan-batches")
	huma.Post(api, "/api/galleries/{galleryId}/scan-batches", c.startBatch)
	huma.Get(api, "/api/galleries/{galleryId}/scan-batches/latest", c.latestBatch)
	huma.Get(api, "/api/scan-batches/{batchId}", c.getBatch)
}
