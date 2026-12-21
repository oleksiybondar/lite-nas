package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/go-playground/validator/v10"

	"lite-nas/shared/authtoken"
	contract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/messaging"
	"lite-nas/shared/roleauth"
)

// registerAIMetadataCleanupRPC exposes the administrator-only metadata cleanup operation.
func (m *scanManager) registerAIMetadataCleanupRPC(
	server messaging.Server,
	client messaging.Client,
	verifier authtoken.Verifier,
) error {
	validate := validator.New(validator.WithRequiredStructEnabled())
	return server.RegisterRPC(contract.AIMetadataCleanupRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		var request contract.AIMetadataCleanupRequest
		if err := decodeMomentsRPC(envelope, &request, validate); err != nil {
			return nil, err
		}
		claims, err := authtoken.VerifyLive(ctx, client, verifier, request.AccessToken)
		if err != nil || !roleauth.MatchesRequirement(claims.Roles, roleauth.RequirementAdministrator) {
			return nil, errors.New("administrator authorization required")
		}
		response, err := m.cleanAIMetadata(ctx)
		if err != nil {
			slog.Error("Moments AI metadata cleanup failed", "error", err)
			return nil, err
		}
		return response, nil
	})
}

// cleanAIMetadata pauses model requests, cancels queued and active AI scans, then deletes their output.
func (m *scanManager) cleanAIMetadata(ctx context.Context) (contract.AIMetadataCleanupResponse, error) {
	m.batchMu.Lock()
	defer m.batchMu.Unlock()

	var settings *applicationSettings
	if m.places != nil {
		settings = m.places.settings
	}
	if settings != nil {
		settings.changes.Lock()
		defer settings.changes.Unlock()
	}
	m.mu.Lock()
	if m.cleaningAI {
		m.mu.Unlock()
		return contract.AIMetadataCleanupResponse{}, errors.New("AI metadata cleanup is already in progress")
	}
	m.cleaningAI = true
	if settings != nil {
		settings.aiStartRequested.Store(false)
	}
	queued := make([]queuedTask, 0)
	remaining := m.queue[:0]
	for _, task := range m.queue {
		if isModelTask(task.job.Kind) {
			queued = append(queued, task)
			continue
		}
		remaining = append(remaining, task)
	}
	m.queue = remaining
	for _, active := range m.active {
		if isModelTask(active.kind) && active.cancel != nil {
			active.cancel()
		}
	}
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.cleaningAI = false
		m.mu.Unlock()
		m.signalQueue()
	}()

	for _, task := range queued {
		m.failQueuedTask(task.job, "cancelled for AI metadata cleanup")
		if task.job.Kind != "VECTOR" && task.job.Kind != "TRANSLATION" {
			go m.cleanJobGrant(task.job.ID)
		}
	}
	m.signalQueue()

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		m.mu.Lock()
		active := m.hasAnyActiveModelLocked()
		m.mu.Unlock()
		if !active {
			break
		}
		select {
		case <-ctx.Done():
			return contract.AIMetadataCleanupResponse{}, ctx.Err()
		case <-ticker.C:
		}
	}
	return cleanAIMetadata(ctx, m.store.db)
}

// cleanAIMetadata removes generated captions, translations, and embeddings atomically.
func cleanAIMetadata(ctx context.Context, db *sql.DB) (contract.AIMetadataCleanupResponse, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return contract.AIMetadataCleanupResponse{}, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `UPDATE scan_batch_steps
		SET status='CANCELLED',error_summary='cancelled for AI metadata cleanup'
		WHERE kind IN ('CAPTION','VECTOR','TRANSLATION') AND status IN ('PLANNED','SUBMITTED')`); err != nil {
		return contract.AIMetadataCleanupResponse{}, err
	}

	var deleted int64
	for _, statement := range []string{
		`DELETE FROM media_caption_translations`,
		`DELETE FROM media_captions`,
		`DELETE FROM media_embeddings`,
		`DELETE FROM gallery_embeddings`,
		`DELETE FROM gallery_text_translations WHERE origin='MODEL'`,
		`DELETE FROM gallery_user_tag_translations WHERE origin='MODEL'`,
	} {
		result, err := tx.ExecContext(ctx, statement)
		if err != nil {
			return contract.AIMetadataCleanupResponse{}, err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return contract.AIMetadataCleanupResponse{}, err
		}
		deleted += count
	}
	if err := tx.Commit(); err != nil {
		return contract.AIMetadataCleanupResponse{}, err
	}
	return contract.AIMetadataCleanupResponse{Deleted: int(deleted)}, nil
}
