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
	m.mu.Unlock()
	workers.NewBaseWorker(func(workerCtx context.Context) {
		for {
			if m.allowParallel && len(m.seats) >= cap(m.seats) {
				select {
				case <-workerCtx.Done():
					return
				case <-m.queueChanged:
					continue
				}
			}
			if task, ok := m.popQueuedTask(); ok {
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
			}
		}
	}).Start(ctx)
	return nil
}

func (m *scanManager) popQueuedTask() (queuedTask, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for index := range m.queue {
		task := m.queue[index]
		if _, running := m.active[task.job.GalleryID]; running {
			continue
		}
		if (task.job.Kind == "CAPTION" || task.job.Kind == "VECTOR" || task.job.Kind == "TRANSLATION") && m.hasActiveModelJobLocked(task.job.Kind) {
			continue
		}
		m.queue = append(m.queue[:index], m.queue[index+1:]...)
		return task, true
	}
	return queuedTask{}, false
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

func (m *scanManager) registerQueueRPC(server messaging.Server, client messaging.Client, verifier authtoken.Verifier) error {
	validate := validator.New(validator.WithRequiredStructEnabled())
	decode := func(envelope messaging.Envelope, target any) error {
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
	authorize := func(ctx context.Context, token string) error {
		claims, err := authtoken.VerifyLive(ctx, client, verifier, token)
		if err != nil || !roleauth.MatchesRequirement(claims.Roles, roleauth.RequirementAdministrator) {
			return errors.New("administrator authorization required")
		}
		return nil
	}
	if err := server.RegisterRPC(contract.QueueListRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		var request contract.QueueListRequest
		if err := decode(envelope, &request); err != nil {
			return nil, err
		}
		if err := authorize(ctx, request.AccessToken); err != nil {
			return nil, err
		}
		return m.listQueue(ctx)
	}); err != nil {
		return err
	}
	return server.RegisterRPC(contract.QueueClearRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		var request contract.QueueClearRequest
		if err := decode(envelope, &request); err != nil {
			return nil, err
		}
		if err := authorize(ctx, request.AccessToken); err != nil {
			return nil, err
		}
		return m.clearQueue(), nil
	})
}

// listQueue returns the administrator-visible queue snapshot without exposing task credentials.
func (m *scanManager) listQueue(ctx context.Context) (contract.QueueListResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	response := contract.QueueListResponse{Items: make([]contract.QueueEntry, 0, len(m.queue)), Running: make([]contract.QueueEntry, 0, len(m.active))}
	for _, task := range m.queue {
		entry, err := m.publicQueueEntry(ctx, task)
		if err != nil {
			return contract.QueueListResponse{}, err
		}
		response.Items = append(response.Items, entry)
	}
	for _, active := range m.active {
		entry, err := m.queueEntryForJob(ctx, active.jobID)
		if err == nil {
			response.Running = append(response.Running, entry)
		} else {
			return contract.QueueListResponse{}, err
		}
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
	return contract.QueueClearResponse{Cleared: len(queued)}
}

func (m *scanManager) publicQueueEntry(ctx context.Context, task queuedTask) (contract.QueueEntry, error) {
	var name string
	if err := m.store.db.QueryRowContext(ctx, `SELECT name FROM galleries WHERE id=?`, task.job.GalleryID).Scan(&name); err != nil {
		return contract.QueueEntry{}, err
	}
	return contract.QueueEntry{ID: task.job.ID, GalleryID: task.job.GalleryID, GalleryName: name, Type: task.job.Kind, User: task.user, Force: task.job.Force, CreatedAt: task.job.CreatedAt}, nil
}

func (m *scanManager) queueEntryForJob(ctx context.Context, id string) (contract.QueueEntry, error) {
	var entry contract.QueueEntry
	for _, table := range []string{"media_scan_jobs", "vector_scan_jobs", "translation_scan_jobs"} {
		err := m.store.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT j.id,j.gallery_id,g.name,j.kind,j.triggered_by,j.force,j.created_at FROM %s j JOIN galleries g ON g.id=j.gallery_id WHERE j.id=?`, table), id).Scan(&entry.ID, &entry.GalleryID, &entry.GalleryName, &entry.Type, &entry.User, &entry.Force, &entry.CreatedAt)
		if err == nil {
			return entry, nil
		}
	}
	return entry, errors.New("active task unavailable")
}
