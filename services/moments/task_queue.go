package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/go-playground/validator/v10"

	"lite-nas/shared/authtoken"
	contract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/messaging"
	"lite-nas/shared/roleauth"
	"lite-nas/shared/workers"
)

type queuedTask struct {
	job      scanJob
	user     string
	auto     bool
	follow   bool
	resume   bool
	deadline time.Time
}

// startQueueWorker executes queued tasks sequentially or with the configured bounded parallelism.
func (m *scanManager) startQueueWorker(ctx context.Context) error {
	m.mu.Lock()
	if m.queueChanged == nil {
		m.queueChanged = make(chan struct{}, 1)
	}
	if m.backgroundModels == nil && m.places != nil && m.places.messaging != nil {
		// Workers can outlive an API restart; acknowledge their release before the first switch.
		m.backgroundModels = map[string]bool{"CAPTION": true, "VECTOR": true, "TRANSLATION": true}
	}
	m.mu.Unlock()
	workers.NewBaseWorker(func(workerCtx context.Context) {
		probe := time.NewTicker(10 * time.Second)
		defer probe.Stop()
		unavailable := make(map[string]bool)
		for {
			if m.allowParallel && len(m.seats) >= cap(m.seats) {
				select {
				case <-workerCtx.Done():
					return
				case <-m.queueChanged:
					continue
				case <-probe.C:
					clear(unavailable)
					continue
				}
			}
			if task, ok := m.peekQueuedTask(unavailable); ok {
				if !m.scanServiceAvailable(workerCtx, task.job.Kind) {
					unavailable[task.job.Kind] = true
					continue
				}
				if err := m.prepareBackgroundModel(workerCtx, task.job.Kind); err != nil {
					unavailable[task.job.Kind] = true
					continue
				}
				if _, ok := m.popQueuedTask(task.job.ID); !ok {
					continue
				}
				m.recordBackgroundModel(task.job.Kind)
				if m.allowParallel {
					m.seats <- struct{}{}
					ready := make(chan struct{})
					go m.executeQueuedTask(workerCtx, task, true, ready)
					<-ready
				} else {
					m.executeQueuedTask(workerCtx, task, false, nil)
				}
				continue
			}
			select {
			case <-workerCtx.Done():
				return
			case <-m.queueChanged:
			case <-probe.C:
				clear(unavailable)
			}
		}
	}).Start(ctx)
	return nil
}

// peekQueuedTask keeps an unstarted task visible to cancellation while its model is probed.
func (m *scanManager) peekQueuedTask(unavailable map[string]bool) (queuedTask, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for index := range m.queue {
		task := m.queue[index]
		if unavailable[task.job.Kind] || (m.cleaningAI && isModelTask(task.job.Kind)) {
			continue
		}
		if _, running := m.active[task.job.GalleryID]; running {
			continue
		}
		if isModelTask(task.job.Kind) {
			if m.hasActiveModelJobLocked(task.job.Kind) || (m.singleBackgroundModel() && m.hasAnyActiveModelLocked()) {
				continue
			}
		}
		return task, true
	}
	return queuedTask{}, false
}

// taskWorker maps every queue kind to its fixed auxiliary worker identity.
func taskWorker(kind string) string {
	switch kind {
	case "CAPTION":
		return "captions"
	case "VECTOR":
		return "vectors"
	case "TRANSLATION":
		return "translate"
	case "MEDIA":
		return "media"
	default:
		return ""
	}
}

// isModelTask distinguishes memory-intensive model tasks from media processing.
func isModelTask(kind string) bool {
	return kind == "CAPTION" || kind == "VECTOR" || kind == "TRANSLATION"
}

// singleBackgroundModel defaults on for legacy settings and reads live policy at dispatch.
func (m *scanManager) singleBackgroundModel() bool {
	if m.places == nil || m.places.settings == nil {
		return true
	}
	value, exists := m.places.settings.modes.Load(contract.SingleBackgroundModelSetting)
	return !exists || value == "true"
}

// hasAnyActiveModelLocked excludes media work from the single-background-model restriction.
func (m *scanManager) hasAnyActiveModelLocked() bool {
	for _, active := range m.active {
		if isModelTask(active.kind) {
			return true
		}
	}
	return false
}

// hasActiveModelTask reports whether a background model job is using a worker.
func (m *scanManager) hasActiveModelTask() bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hasAnyActiveModelLocked()
}

// recordBackgroundModel remembers dispatches even while the policy is disabled.
func (m *scanManager) recordBackgroundModel(kind string) {
	if !isModelTask(kind) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.backgroundModels == nil {
		m.backgroundModels = make(map[string]bool)
	}
	m.backgroundModels[kind] = true
}

// prepareBackgroundModel unloads previous workers before claiming a different model task.
// The dispatcher owns transitions; RPC failure leaves the next task queued for retry.
func (m *scanManager) prepareBackgroundModel(ctx context.Context, kind string) error {
	if !isModelTask(kind) || !m.singleBackgroundModel() || m.places == nil || m.places.messaging == nil {
		return nil
	}
	m.mu.Lock()
	active := m.hasAnyActiveModelLocked()
	m.mu.Unlock()
	if active {
		return errors.New("background model task is still running")
	}
	for _, previous := range []struct{ kind, id string }{
		{"CAPTION", "caption"}, {"VECTOR", "embedding"}, {"TRANSLATION", "translate"},
	} {
		m.mu.Lock()
		used := m.backgroundModels[previous.kind]
		m.mu.Unlock()
		if !used || previous.kind == kind {
			continue
		}
		if m.places.permitsModel(previous.kind) {
			if err := m.places.unloadModel(ctx, previous.id); err != nil {
				return err
			}
		}
		m.mu.Lock()
		delete(m.backgroundModels, previous.kind)
		m.mu.Unlock()
	}
	return nil
}

// popQueuedTask claims the exact task only after its model has reported readiness.
func (m *scanManager) popQueuedTask(id string) (queuedTask, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for index, task := range m.queue {
		if task.job.ID == id {
			if m.cleaningAI && isModelTask(task.job.Kind) {
				return queuedTask{}, false
			}
			if _, running := m.active[task.job.GalleryID]; running {
				return queuedTask{}, false
			}
			m.queue = append(m.queue[:index], m.queue[index+1:]...)
			if isModelTask(task.job.Kind) {
				if m.active == nil {
					m.active = make(map[string]*activeScan)
				}
				m.active[task.job.GalleryID] = &activeScan{jobID: task.job.ID, kind: task.job.Kind}
			}
			return task, true
		}
	}
	return queuedTask{}, false
}

// scanServiceAvailable keeps work queued until its required auxiliary service is ready.
func (m *scanManager) scanServiceAvailable(ctx context.Context, kind string) bool {
	if !m.places.permitsModel(kind) || (kind == "MEDIA" && !m.places.permitsMediaProcessor()) {
		return false
	}
	if m.places == nil || m.places.messaging == nil {
		return true
	}
	subject := ""
	switch kind {
	case "MEDIA":
		if m.places.settings == nil {
			return true
		}
		subject = contract.MediaStatusRPCSubject
	case "CAPTION":
		subject = "moments.captions.rpc.status"
	case "VECTOR":
		subject = "moments.vectors.rpc.status"
	case "TRANSLATION":
		subject = "moments.translate.rpc.status"
	default:
		return true
	}
	var status struct {
		Ready bool `json:"ready"`
	}
	return requestModelService(ctx, m.places.messaging, subject, struct{}{}, &status, 5*time.Second) == nil && status.Ready
}

// hasActiveModelJobLocked reports whether a scan of the same model kind is already active.
func (m *scanManager) hasActiveModelJobLocked(kind string) bool {
	for _, scan := range m.active {
		if scan.kind == kind {
			return true
		}
	}
	return false
}

func (m *scanManager) signalQueue() {
	select {
	case m.queueChanged <- struct{}{}:
	default:
	}
}

func (m *scanManager) enqueueTask(task queuedTask) (scanJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cleaningAI && isModelTask(task.job.Kind) {
		if task.job.Kind == "VECTOR" || task.job.Kind == "TRANSLATION" {
			m.deleteQueuedJob(task.job)
		} else {
			m.discardPreparedJob(task.job.ID)
		}
		return scanJob{}, errors.New("AI metadata cleanup is in progress")
	}
	if active := m.active[task.job.GalleryID]; active != nil {
		if active.kind == task.job.Kind {
			if task.job.Kind == "VECTOR" || task.job.Kind == "TRANSLATION" {
				m.deleteQueuedJob(task.job)
			} else {
				m.discardPreparedJob(task.job.ID)
			}
			if task.auto {
				return scanJob{ID: active.jobID, GalleryID: task.job.GalleryID, Kind: task.job.Kind, Status: "RUNNING"}, nil
			}
			return scanJob{}, errors.New("gallery task is already running")
		}
	}
	for index := range m.queue {
		queued := &m.queue[index]
		if queued.job.GalleryID == task.job.GalleryID && queued.job.Kind == task.job.Kind {
			if !task.auto {
				old := *queued
				m.queue = append(m.queue[:index], m.queue[index+1:]...)
				m.failQueuedTask(old.job, "overridden by a later user request")
				if old.job.Kind != "VECTOR" && old.job.Kind != "TRANSLATION" {
					go m.cleanJobGrant(old.job.ID)
				}
				break
			}
			if task.job.Kind == "VECTOR" || task.job.Kind == "TRANSLATION" {
				m.deleteQueuedJob(task.job)
			} else {
				m.discardPreparedJob(task.job.ID)
			}
			return queued.job, nil
		}
	}
	if len(m.queue) >= 10000 {
		if task.job.Kind == "VECTOR" || task.job.Kind == "TRANSLATION" {
			m.deleteQueuedJob(task.job)
		} else {
			m.discardPreparedJob(task.job.ID)
		}
		return scanJob{}, errors.New("Moments task queue is full")
	}
	m.queue = append(m.queue, task)
	select {
	case m.queueChanged <- struct{}{}:
	default:
	}
	return task.job, nil
}

func (m *scanManager) deleteQueuedJob(job scanJob) {
	table := "media_scan_jobs"
	if job.Kind == "VECTOR" {
		table = "vector_scan_jobs"
	} else if job.Kind == "TRANSLATION" {
		table = "translation_scan_jobs"
	}
	_, _ = m.store.db.Exec(`DELETE FROM `+table+` WHERE id=?`, job.ID)
}

func (m *scanManager) executeQueuedTask(ctx context.Context, task queuedTask, reserved bool, ready chan<- struct{}) {
	timeout := 20 * time.Minute
	if task.job.Kind == "CAPTION" {
		timeout = captionJobLifetime
	}
	if task.job.Kind == "VECTOR" || task.job.Kind == "TRANSLATION" {
		timeout = 24 * time.Hour
	}
	var jobCtx context.Context
	var cancel context.CancelFunc
	if !task.deadline.IsZero() {
		jobCtx, cancel = context.WithDeadline(ctx, task.deadline)
	} else {
		jobCtx, cancel = context.WithTimeout(ctx, timeout)
	}
	defer cancel()
	m.mu.Lock()
	if !reserved {
		m.seats <- struct{}{}
	}
	if isModelTask(task.job.Kind) && m.cleaningAI {
		cancel()
	}
	m.active[task.job.GalleryID] = &activeScan{jobID: task.job.ID, kind: task.job.Kind, automatic: task.auto, followVector: task.follow, cancel: cancel}
	m.mu.Unlock()
	if ready != nil {
		close(ready)
	}
	switch task.job.Kind {
	case "MEDIA":
		m.run(jobCtx, task.job, task.user)
	case "CAPTION":
		m.runCaptionScan(jobCtx, task.job, task.user, task.job.Force, task.resume)
	case "VECTOR":
		m.runVectorScan(jobCtx, task.job, task.user)
	case "TRANSLATION":
		m.runTranslationScan(jobCtx, task.job, task.user)
	}
}

func (m *scanManager) failQueuedTask(job scanJob, reason string) {
	if job.Kind == "TRANSLATION" {
		_, _ = m.store.db.Exec(`UPDATE translation_scan_jobs SET status='FAILED',finished_at=?,error_summary=? WHERE id=?`, timestamp(), reason, job.ID)
	} else if job.Kind == "VECTOR" {
		_, _ = m.store.db.Exec(`UPDATE vector_scan_jobs SET status='FAILED',finished_at=?,error_summary=? WHERE id=?`, timestamp(), reason, job.ID)
	} else {
		m.finish(job.ID, "FAILED", reason)
	}
}

// registerQueueRPC exposes authenticated queue reads and administrator-only clearing over NATS.
func (m *scanManager) registerQueueRPC(server messaging.Server, client messaging.Client, verifier authtoken.Verifier) error {
	validate := validator.New(validator.WithRequiredStructEnabled())
	authorize := func(ctx context.Context, token string) error {
		claims, err := authtoken.VerifyLive(ctx, client, verifier, token)
		if err != nil || !roleauth.MatchesRequirement(claims.Roles, roleauth.RequirementAdministrator) {
			return errors.New("administrator authorization required")
		}
		return nil
	}
	if err := server.RegisterRPC(contract.QueueListRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		var request contract.QueueListRequest
		if err := decodeMomentsRPC(envelope, &request, validate); err != nil {
			return nil, err
		}
		claims, err := authtoken.VerifyLive(ctx, client, verifier, request.AccessToken)
		if err != nil {
			return nil, err
		}
		return m.listQueue(ctx, claims.Subject)
	}); err != nil {
		return err
	}
	return server.RegisterRPC(contract.QueueClearRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		var request contract.QueueClearRequest
		if err := decodeMomentsRPC(envelope, &request, validate); err != nil {
			return nil, err
		}
		if err := authorize(ctx, request.AccessToken); err != nil {
			return nil, err
		}
		return m.clearQueue(), nil
	})
}

// listQueue returns pending, planned, and running tasks for galleries the caller can read.
func (m *scanManager) listQueue(ctx context.Context, user string) (contract.QueueListResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	galleries, err := m.readableQueueGalleries(ctx, user)
	if err != nil {
		return contract.QueueListResponse{}, err
	}
	response := contract.QueueListResponse{Items: make([]contract.QueueEntry, 0, len(m.queue)), Running: make([]contract.QueueEntry, 0, len(m.active))}
	for _, task := range m.queue {
		name, readable := galleries[task.job.GalleryID]
		if !readable {
			continue
		}
		response.Items = append(response.Items, contract.QueueEntry{
			ID: task.job.ID, GalleryID: task.job.GalleryID, GalleryName: name,
			Type: task.job.Kind, Worker: taskWorker(task.job.Kind), User: task.user, Force: task.job.Force, CreatedAt: task.job.CreatedAt,
		})
	}
	for galleryID, active := range m.active {
		if _, readable := galleries[galleryID]; !readable {
			continue
		}
		entry, err := m.queueEntryForJob(ctx, active.jobID)
		if err != nil {
			return contract.QueueListResponse{}, err
		}
		response.Running = append(response.Running, entry)
	}
	rows, err := m.store.db.QueryContext(ctx, `SELECT b.id,s.position,b.gallery_id,g.name,s.kind,b.requested_by,s.force,b.created_at
		FROM scan_batch_steps s JOIN scan_batches b ON b.id=s.batch_id JOIN galleries g ON g.id=b.gallery_id
		WHERE b.status='READY' AND s.status='PLANNED' ORDER BY b.created_at,s.position`)
	if err != nil {
		return contract.QueueListResponse{}, err
	}
	for rows.Next() {
		var batchID string
		var position int
		var entry contract.QueueEntry
		if err := rows.Scan(&batchID, &position, &entry.GalleryID, &entry.GalleryName, &entry.Type, &entry.User, &entry.Force, &entry.CreatedAt); err != nil {
			_ = rows.Close()
			return contract.QueueListResponse{}, err
		}
		if _, readable := galleries[entry.GalleryID]; !readable {
			continue
		}
		entry.ID = fmt.Sprintf("%s:%d", batchID, position)
		entry.Worker = taskWorker(entry.Type)
		response.Items = append(response.Items, entry)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return contract.QueueListResponse{}, err
	}
	return response, nil
}

// clearQueue removes pending work and records each removed job as failed.
func (m *scanManager) clearQueue() contract.QueueClearResponse {
	m.mu.Lock()
	queued := m.queue
	m.queue = nil
	m.mu.Unlock()
	for _, task := range queued {
		m.failQueuedTask(task.job, "cleared by administrator")
		if task.job.Kind != "VECTOR" && task.job.Kind != "TRANSLATION" {
			go m.cleanJobGrant(task.job.ID)
		}
	}
	result, err := m.store.db.Exec(`UPDATE scan_batch_steps SET status='CANCELLED',error_summary='cleared by administrator'
		WHERE status='PLANNED' AND batch_id IN (SELECT id FROM scan_batches WHERE status='READY')`)
	if err != nil {
		return contract.QueueClearResponse{Cleared: len(queued)}
	}
	planned, _ := result.RowsAffected()
	return contract.QueueClearResponse{Cleared: len(queued) + int(planned)}
}

// readableQueueGalleries captures gallery access once for all states in a queue snapshot.
func (m *scanManager) readableQueueGalleries(ctx context.Context, user string) (map[string]string, error) {
	rows, err := m.store.db.QueryContext(ctx, `SELECT g.id,g.name FROM galleries g WHERE `+readableGalleryPredicate, user, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	galleries := make(map[string]string)
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		galleries[id] = name
	}
	return galleries, rows.Err()
}

func (m *scanManager) queueEntryForJob(ctx context.Context, id string) (contract.QueueEntry, error) {
	var entry contract.QueueEntry
	for _, table := range []string{"media_scan_jobs", "vector_scan_jobs", "translation_scan_jobs"} {
		err := m.store.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT j.id,j.gallery_id,g.name,j.kind,
			CASE WHEN EXISTS(SELECT 1 FROM scan_batches b WHERE b.id=j.triggered_by) THEN j.requested_by ELSE j.triggered_by END,
			j.force,j.created_at FROM %s j JOIN galleries g ON g.id=j.gallery_id WHERE j.id=?`, table), id).Scan(&entry.ID, &entry.GalleryID, &entry.GalleryName, &entry.Type, &entry.User, &entry.Force, &entry.CreatedAt)
		if err == nil {
			entry.Worker = taskWorker(entry.Type)
			return entry, nil
		}
	}
	return entry, errors.New("active task unavailable")
}

// decodeMomentsRPC validates the complete payload for Moments RPCs.
func decodeMomentsRPC(envelope messaging.Envelope, target any, validate *validator.Validate) error {
	if len(envelope.Payload) > 16*1024 {
		return errors.New("request too large")
	}
	decoder := json.NewDecoder(bytes.NewReader(envelope.Payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("unexpected trailing JSON")
	}
	if err := validate.Struct(target); err != nil {
		return err
	}
	return nil
}
