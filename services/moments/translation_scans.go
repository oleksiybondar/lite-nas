package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"lite-nas/shared/fileaccess"
)

// queueTranslationAfterEdit schedules a refresh without delaying a metadata save.
func (c galleryController) queueTranslationAfterEdit(galleryID, owner string) {
	if c.scans == nil || !c.scans.automaticTranslations || !c.scans.places.permitsModel("TRANSLATION") {
		return
	}
	if _, err := c.scans.startTranslation(galleryID, owner, "service", false); err != nil {
		slog.Warn("Moments translation deferred to periodic scan", "gallery_id", galleryID, "error", err)
	}
}

// startTranslationScan queues a model pass for one gallery's text and image captions.
func (c galleryController) startTranslationScan(ctx context.Context, input *captionScanInput) (*scanOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	token := accessToken(input.Authorization, input.AccessToken)
	if _, err := c.imageAIGallery(ctx, input.ID, user, token, input.Body.Path); err != nil {
		return nil, err
	}
	if input.Body.Path != "" {
		var generated bool
		if err := c.store.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM media_captions WHERE path=?)`, input.Body.Path).Scan(&generated); err != nil {
			return nil, huma.Error500InternalServerError("caption lookup failed")
		}
		if !generated {
			return nil, huma.Error409Conflict("image has no caption to translate")
		}
	}
	job, err := c.scans.startTranslationWithSource(input.ID, user, user, input.Body.Force, input.Body.Path)
	if err != nil {
		return nil, err
	}
	if err := c.loadScanMetadataStatus(ctx, &job); err != nil {
		return nil, huma.Error500InternalServerError("scan metadata status lookup failed")
	}
	return &scanOutput{Status: http.StatusAccepted, Body: job}, nil
}

// startTranslation records a durable job before entering the bounded Moments queue.
func (m *scanManager) startTranslation(galleryID, user, triggeredBy string, force bool) (scanJob, error) {
	return m.startTranslationWithSource(galleryID, user, triggeredBy, force, "")
}

// startTranslationWithSource persists an optional photo path for restart and retry.
func (m *scanManager) startTranslationWithSource(galleryID, user, triggeredBy string, force bool, path string) (scanJob, error) {
	if !m.places.permitsModel("TRANSLATION") {
		return scanJob{}, huma.Error503ServiceUnavailable("Moments AI processing is disabled")
	}
	job := scanJob{ID: uuid.NewString(), GalleryID: galleryID, Kind: "TRANSLATION", TriggeredBy: triggeredBy, Force: force, Status: "PENDING", CreatedAt: timestamp()}
	_, err := m.store.db.Exec(`INSERT INTO translation_scan_jobs(id,gallery_id,requested_by,triggered_by,kind,force,status,created_at,source_path) VALUES(?,?,?,?,?,?,?,?,?)`, job.ID, galleryID, user, triggeredBy, job.Kind, force, job.Status, job.CreatedAt, path)
	if err != nil {
		return scanJob{}, huma.Error500InternalServerError("translation job creation failed")
	}
	queued, err := m.enqueueTask(queuedTask{job: job, user: user, auto: triggeredBy == "service"})
	if err != nil {
		return scanJob{}, huma.Error429TooManyRequests("scan queue full")
	}
	return queued, nil
}

// translationHash identifies the exact original text used by a generated value.
func translationHash(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// detectTranslationLanguage asks the isolated model service to identify the input.
func (m *scanManager) detectTranslationLanguage(ctx context.Context, value string) (string, error) {
	if !validLocalTranslationText(value) {
		return "", errInvalidAIInput
	}
	var reply languageReply
	err := requestModelService(ctx, m.places.messaging, "moments.translate.rpc.detect", struct {
		Text string `json:"text"`
	}{value}, &reply, 15*time.Second)
	if err != nil || !validTranslationLanguage(reply.Language) {
		return "", errors.New("translation language detection failed")
	}
	return reply.Language, nil
}

// translateMetadata makes one bounded request to the offline OPUS service.
func (m *scanManager) translateMetadata(ctx context.Context, value, source, target string) (string, error) {
	if !validLocalTranslationText(value) || !validTranslationLanguage(source) || !validTranslationLanguage(target) {
		return "", errInvalidAIInput
	}
	var reply localTranslationReply
	err := requestModelService(ctx, m.places.messaging, "moments.translate.rpc.translate", struct {
		Text   string `json:"text"`
		Source string `json:"source"`
		Target string `json:"target"`
	}{value, source, target}, &reply, 120*time.Second)
	if err != nil || !validLocalTranslationText(reply.Value) || reply.Model != localTranslationModel {
		return "", errors.New("translation model failed")
	}
	return reply.Value, nil
}

// translateSource writes generated languages while preserving manual corrections.
func (m *scanManager) translateSource(ctx context.Context, id, field, value, sourceLanguage string, force bool) error {
	if value == "" {
		return nil
	}
	table, idColumn := translationIdentifiers(field)
	if table == "" || !validLocalTranslationText(value) || !validTranslationLanguage(sourceLanguage) {
		return errInvalidAIInput
	}
	hash := translationHash(value)
	english := value
	if sourceLanguage != "en" {
		var saved, origin, savedHash string
		err := m.store.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT value,origin,source_hash FROM %s WHERE %s=? AND field=? AND language='en'`, table, idColumn), id, field).Scan(&saved, &origin, &savedHash)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err == nil && savedHash == hash && (origin == "MANUAL" || !force) {
			english = saved
		} else {
			english, err = m.translateMetadata(ctx, value, sourceLanguage, "en")
			if err != nil {
				return err
			}
		}
	}
	for _, target := range []string{"en", "uk", "da"} {
		if target == sourceLanguage {
			continue
		}
		current, err := m.currentTranslationSource(ctx, id, field)
		if err != nil || current != value {
			return errors.New("source changed during translation")
		}
		var origin, oldHash string
		err = m.store.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT origin,source_hash FROM %s WHERE %s=? AND field=? AND language=?`, table, idColumn), id, field, target).Scan(&origin, &oldHash)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if origin == "MANUAL" {
			_, err = m.store.db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET needs_review=? WHERE %s=? AND field=? AND language=?`, table, idColumn), oldHash != hash, id, field, target)
			if err != nil {
				return err
			}
			continue
		}
		if origin == "MODEL" && oldHash == hash && !force {
			continue
		}
		translated := english
		if target != "en" {
			translated, err = m.translateMetadata(ctx, english, "en", target)
			if err != nil {
				return err
			}
		}
		limit := 4000
		if field != "description" {
			limit = 160
		}
		if utf8.RuneCountInString(translated) > limit {
			return errors.New("translation exceeds field limit")
		}
		if err := m.saveModelTranslation(ctx, id, field, target, value, translated, localTranslationModel); err != nil {
			return err
		}
	}
	return nil
}

// translationIdentifiers returns only schema-owned identifiers for deterministic fields.
func translationIdentifiers(field string) (table, idColumn string) {
	switch field {
	case "name", "description":
		return "gallery_text_translations", "gallery_id"
	case "value":
		return "gallery_user_tag_translations", "tag_id"
	default:
		return "", ""
	}
}

// validTranslationResult applies field limits and server-owned provenance at publication.
func validTranslationResult(field, translated, model string) bool {
	maxRunes := 160
	switch field {
	case "name", "value":
	case "description":
		maxRunes = 4000
	case "caption":
		maxRunes = 1024
	default:
		return false
	}
	if !validAIText(translated, maxRunes*utf8.UTFMax) || utf8.RuneCountInString(translated) > maxRunes {
		return false
	}
	return model == localTranslationModel
}

// saveModelTranslation checks the source and manual origin in one write transaction.
func (m *scanManager) saveModelTranslation(ctx context.Context, id, field, target, source, translated, model string) error {
	table, idColumn := translationIdentifiers(field)
	if table == "" || !validTranslationLanguage(target) || !validTranslationResult(field, translated, model) {
		return errInvalidAIInput
	}
	tx, err := m.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var sourceQuery string
	switch field {
	case "name":
		sourceQuery = `SELECT name FROM galleries WHERE id=?`
	case "description":
		sourceQuery = `SELECT description FROM galleries WHERE id=?`
	case "value":
		sourceQuery = `SELECT value FROM gallery_user_tags WHERE id=?`
	default:
		return errors.New("unknown translation field")
	}
	var current string
	if err := tx.QueryRowContext(ctx, sourceQuery, id).Scan(&current); err != nil {
		return err
	}
	if current != source {
		return errors.New("source changed during translation")
	}
	var origin string
	err = tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT origin FROM %s WHERE %s=? AND field=? AND language=?`, table, idColumn), id, field, target).Scan(&origin)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if origin == "MANUAL" {
		return nil
	}
	_, err = tx.ExecContext(ctx, fmt.Sprintf(`INSERT INTO %s(%s,field,language,value,origin,source_hash,model_id,needs_review,updated_at) VALUES(?,?,?,?,'MODEL',?,?,0,?) ON CONFLICT(%s,field,language) DO UPDATE SET value=excluded.value,origin='MODEL',source_hash=excluded.source_hash,model_id=excluded.model_id,needs_review=0,updated_at=excluded.updated_at`, table, idColumn, idColumn), id, field, target, translated, translationHash(source), model, timestamp())
	if err != nil {
		return err
	}
	return tx.Commit()
}

// currentTranslationSource checks that a delayed model reply still belongs to this text.
func (m *scanManager) currentTranslationSource(ctx context.Context, id, field string) (string, error) {
	var value string
	var err error
	switch field {
	case "name":
		err = m.store.db.QueryRowContext(ctx, `SELECT name FROM galleries WHERE id=?`, id).Scan(&value)
	case "description":
		err = m.store.db.QueryRowContext(ctx, `SELECT description FROM galleries WHERE id=?`, id).Scan(&value)
	case "value":
		err = m.store.db.QueryRowContext(ctx, `SELECT value FROM gallery_user_tags WHERE id=?`, id).Scan(&value)
	default:
		return "", errors.New("unknown translation field")
	}
	return value, err
}

// runTranslationScan translates gallery text, user tags, and English captions.
func (m *scanManager) runTranslationScan(ctx context.Context, job scanJob, user string) {
	defer m.release(job)
	finish := func(status, summary string) {
		_, _ = m.store.db.Exec(`UPDATE translation_scan_jobs SET status=?,finished_at=?,error_summary=? WHERE id=?`, status, timestamp(), summary, job.ID)
	}
	_, _ = m.store.db.Exec(`UPDATE translation_scan_jobs SET status='RUNNING',started_at=? WHERE id=?`, timestamp(), job.ID)
	if !m.places.permitsModel("TRANSLATION") || m.places == nil || m.places.messaging == nil {
		finish("FAILED", "translation service unavailable")
		return
	}
	var name, description, owner string
	if err := m.store.db.QueryRowContext(ctx, `SELECT name,description,owner_id FROM galleries WHERE id=?`, job.GalleryID).Scan(&name, &description, &owner); err != nil {
		finish("FAILED", "gallery unavailable")
		return
	}
	var imagePath string
	if err := m.store.db.QueryRowContext(ctx, `SELECT source_path FROM translation_scan_jobs WHERE id=?`, job.ID).Scan(&imagePath); err != nil {
		finish("FAILED", "translation source unavailable")
		return
	}
	if imagePath != "" {
		controller := galleryController{store: m.store}
		if err := controller.authorizeQueuedImage(ctx, job.GalleryID, user, imagePath); err != nil {
			finish("FAILED", "image no longer authorized")
			return
		}
		if err := m.translateImageJob(ctx, job, imagePath); err != nil {
			slog.Warn("Moments image translation failed", "gallery_id", job.GalleryID)
			if ctx.Err() != nil {
				finish("CANCELLED", "translation cancelled")
			} else {
				finish("FAILED", "image caption could not be translated")
			}
			return
		}
		finish("COMPLETED", "")
		return
	}
	if owner != user {
		finish("FAILED", "gallery unavailable")
		return
	}
	type source struct{ id, field, value string }
	sources := []source{{job.GalleryID, "name", name}, {job.GalleryID, "description", description}}
	rows, err := m.store.db.QueryContext(ctx, `SELECT id,value FROM gallery_user_tags WHERE gallery_id=? ORDER BY id`, job.GalleryID)
	if err != nil {
		finish("FAILED", "tags unavailable")
		return
	}
	for rows.Next() {
		var tag source
		if err = rows.Scan(&tag.id, &tag.value); err != nil {
			break
		}
		tag.field = "value"
		sources = append(sources, tag)
	}
	if err == nil {
		err = rows.Err()
	}
	_ = rows.Close()
	if err != nil {
		finish("FAILED", "tags unavailable")
		return
	}
	rows, err = m.store.db.QueryContext(ctx, `SELECT DISTINCT mc.path,mc.caption FROM gallery_media gm JOIN media_captions mc ON mc.path=gm.path WHERE gm.gallery_id=? ORDER BY mc.path`, job.GalleryID)
	if err != nil {
		finish("FAILED", "captions unavailable")
		return
	}
	type captionSource struct{ path, value string }
	var captions []captionSource
	for rows.Next() {
		var caption captionSource
		if err = rows.Scan(&caption.path, &caption.value); err != nil {
			break
		}
		captions = append(captions, caption)
	}
	if err == nil {
		err = rows.Err()
	}
	_ = rows.Close()
	if err != nil {
		finish("FAILED", "captions unavailable")
		return
	}
	_, _ = m.store.db.Exec(`UPDATE translation_scan_jobs SET total_items=? WHERE id=?`, len(sources)+len(captions), job.ID)
	processed, failures := 0, 0
	recordProgress := func(failed bool) {
		processed++
		if failed {
			failures++
		}
		if _, err := m.store.db.Exec(`UPDATE translation_scan_jobs SET processed_items=?,successful_items=?,failed_items=? WHERE id=?`, processed, processed-failures, failures, job.ID); err != nil {
			slog.Warn("Moments translation progress update failed", "job_id", job.ID, "error", err)
		}
	}
	for _, item := range sources {
		if ctx.Err() != nil {
			finish("CANCELLED", "translation cancelled")
			return
		}
		if item.value == "" {
			recordProgress(false)
			continue
		}
		var language, savedHash string
		var detectErr error
		if item.field == "value" {
			detectErr = m.store.db.QueryRowContext(ctx, `SELECT language,source_hash FROM gallery_user_tag_languages WHERE tag_id=?`, item.id).Scan(&language, &savedHash)
		} else {
			detectErr = m.store.db.QueryRowContext(ctx, `SELECT language,source_hash FROM gallery_text_languages WHERE gallery_id=? AND field=?`, item.id, item.field).Scan(&language, &savedHash)
		}
		if errors.Is(detectErr, sql.ErrNoRows) || (detectErr == nil && savedHash != translationHash(item.value)) {
			language, detectErr = m.detectTranslationLanguage(ctx, item.value)
			if detectErr == nil && item.field == "value" {
				_, detectErr = m.store.db.ExecContext(ctx, `INSERT INTO gallery_user_tag_languages(tag_id,language,source_hash) VALUES(?,?,?) ON CONFLICT(tag_id) DO UPDATE SET language=excluded.language,source_hash=excluded.source_hash`, item.id, language, translationHash(item.value))
			} else if detectErr == nil {
				_, detectErr = m.store.db.ExecContext(ctx, `INSERT INTO gallery_text_languages(gallery_id,field,language,source_hash) VALUES(?,?,?,?) ON CONFLICT(gallery_id,field) DO UPDATE SET language=excluded.language,source_hash=excluded.source_hash`, item.id, item.field, language, translationHash(item.value))
			}
		}
		if detectErr == nil {
			if item.field == "value" {
				detectErr = m.translateTag(ctx, item.id, item.value, language, job.Force)
			} else {
				detectErr = m.translateSource(ctx, item.id, item.field, item.value, language, job.Force)
			}
		}
		if detectErr != nil {
			slog.Warn("Moments translation item failed", "gallery_id", job.GalleryID, "field", item.field, "error", detectErr)
		}
		recordProgress(detectErr != nil)
	}
	// Captions share an English source. Group a few by direction without
	// delaying completion of any one caption until the end of the gallery.
	const captionBatchSize = 16
	for start := 0; start < len(captions); start += captionBatchSize {
		batch := captions[start:min(start+captionBatchSize, len(captions))]
		var done [captionBatchSize]bool
		for _, language := range []string{"uk", "da"} {
			for index, caption := range batch {
				if ctx.Err() != nil {
					finish("CANCELLED", "translation cancelled")
					return
				}
				if done[index] {
					continue
				}
				var err error
				if caption.value != "" {
					err = m.translateCaptionLanguage(ctx, caption.path, caption.value, language, job.Force)
					if ctx.Err() != nil {
						finish("CANCELLED", "translation cancelled")
						return
					}
				}
				if err != nil {
					slog.Warn("Moments caption translation failed", "gallery_id", job.GalleryID, "path", caption.path, "error", err)
				}
				if err != nil || caption.value == "" || language == "da" {
					done[index] = true
					recordProgress(err != nil)
				}
			}
		}
	}
	if failures > 0 {
		finish("PARTIAL", "some translations failed")
	} else {
		finish("COMPLETED", "")
	}
}

// translateImageJob reads only the selected caption while the image remains linked.
func (m *scanManager) translateImageJob(ctx context.Context, job scanJob, path string) error {
	var caption string
	err := m.store.db.QueryRowContext(ctx, `SELECT mc.caption FROM media_captions mc
		JOIN gallery_media gm ON gm.path=mc.path WHERE gm.gallery_id=? AND gm.path=?
		AND gm.media_type IN ('IMAGE','LIVE_PHOTO')`, job.GalleryID, path).Scan(&caption)
	if err != nil {
		return err
	}
	if _, err := m.store.db.ExecContext(ctx, `UPDATE translation_scan_jobs SET total_items=1 WHERE id=?`, job.ID); err != nil {
		return err
	}
	err = m.translateCaption(ctx, path, caption, job.Force)
	if err != nil {
		_, _ = m.store.db.ExecContext(ctx, `UPDATE translation_scan_jobs SET processed_items=1,failed_items=1 WHERE id=?`, job.ID)
		return err
	}
	_, err = m.store.db.ExecContext(ctx, `UPDATE translation_scan_jobs SET processed_items=1,successful_items=1 WHERE id=?`, job.ID)
	return err
}

// translateTag applies the same generation policy to one gallery-owned tag.
func (m *scanManager) translateTag(ctx context.Context, id, value, source string, force bool) error {
	return m.translateSource(ctx, id, "value", value, source, force)
}

// translateCaption refreshes cached model text for both non-English display languages.
func (m *scanManager) translateCaption(ctx context.Context, path, original string, force bool) error {
	for _, language := range []string{"uk", "da"} {
		if err := m.translateCaptionLanguage(ctx, path, original, language, force); err != nil {
			return err
		}
	}
	return nil
}

// translateCaptionLanguage refreshes one target only if its cached source is stale or forced.
func (m *scanManager) translateCaptionLanguage(ctx context.Context, path, original, language string, force bool) error {
	var savedHash string
	err := m.store.db.QueryRowContext(ctx, `SELECT source_hash FROM media_caption_translations WHERE path=? AND language=?`, path, language).Scan(&savedHash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if savedHash == translationHash(original) && !force {
		return nil
	}
	translated, err := m.translateMetadata(ctx, original, "en", language)
	if err != nil {
		return err
	}
	return m.saveCaptionTranslation(ctx, path, original, language, translated, localTranslationModel)
}

// saveCaptionTranslation publishes derived text only while its original still matches.
func (m *scanManager) saveCaptionTranslation(ctx context.Context, path, original, language, translated, model string) error {
	if fileaccess.ValidateHostPath(path) != nil || !safeAITextEncoding(path) ||
		(language != "uk" && language != "da") || !validTranslationResult("caption", translated, model) {
		return errInvalidAIInput
	}
	tx, err := m.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT caption FROM media_captions WHERE path=?`, path).Scan(&current); err != nil {
		return err
	}
	if current != original {
		return errors.New("caption changed during translation")
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO media_caption_translations(path,language,caption,search_key,source_hash,updated_at,model_id)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(path,language) DO UPDATE SET caption=excluded.caption,search_key=excluded.search_key,
		source_hash=excluded.source_hash,updated_at=excluded.updated_at,model_id=excluded.model_id`,
		path, language, translated, searchKey(translated), translationHash(original), timestamp(), model)
	if err != nil {
		return err
	}
	return tx.Commit()
}
