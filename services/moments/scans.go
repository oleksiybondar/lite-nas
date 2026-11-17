package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"lite-nas/shared/browserauth"
	"lite-nas/shared/servicetoken"
)

// scanJob is the durable, caller-visible snapshot of one media or caption scan.
type scanJob struct {
	ID              string             `json:"id"`
	GalleryID       string             `json:"galleryId"`
	SourceVersion   string             `json:"-"`
	Kind            string             `json:"kind"`
	TriggeredBy     string             `json:"triggeredBy"`
	Force           bool               `json:"force"`
	FollowVector    bool               `json:"-"`
	Status          string             `json:"status"`
	TotalItems      *int               `json:"totalItems"`
	ProcessedItems  int                `json:"processedItems"`
	SuccessfulItems int                `json:"successfulItems"`
	FailedItems     int                `json:"failedItems"`
	CreatedAt       string             `json:"createdAt"`
	StartedAt       *string            `json:"startedAt"`
	FinishedAt      *string            `json:"finishedAt"`
	ErrorSummary    *string            `json:"errorSummary"`
	MetadataStatus  scanMetadataStatus `json:"metadataStatus"`
}

// scanMetadataStatus summarizes metadata currently published for the job's gallery.
type scanMetadataStatus struct {
	PublishedItems int `json:"publishedItems"`
	MetadataItems  int `json:"metadataItems"`
	TaggedItems    int `json:"taggedItems"`
}

// scanOutput gives start and polling routes the same progress shape.
type scanOutput struct {
	Status int
	Body   scanJob
}

// scanIDInput validates a scan identifier and caller credentials.
type scanIDInput struct {
	GalleryAuth
	ID string `path:"scanId" format:"uuid"`
}

// scanListInput bounds job history for one visible gallery.
type scanListInput struct {
	GalleryAuth
	ID     string `path:"galleryId" format:"uuid"`
	Kind   string `query:"kind" enum:"MEDIA,CAPTION,VECTOR,TRANSLATION"`
	Limit  int    `query:"limit" minimum:"1" maximum:"100"`
	Offset int    `query:"offset" minimum:"0" maximum:"100000"`
}

// captionScanInput accepts an explicit request to regenerate saved captions.
type captionScanInput struct {
	GalleryAuth
	ID   string `path:"galleryId" format:"uuid"`
	Body struct {
		Force bool `json:"force"`
	}
}

// scanListOutput pages scan history without exposing another user's jobs.
type scanListOutput struct {
	Body struct {
		Items []scanJob `json:"items"`
	}
}

// activeScan holds the user token only in process memory and a cancellation handle.
type activeScan struct {
	jobID        string
	kind         string
	token        string
	automatic    bool
	followVector bool
	cancel       context.CancelFunc
}

// scanManager bounds concurrent work and owns user-token renewal.
type scanManager struct {
	store                 *galleryStore
	auth                  browserauth.AuthService
	files                 fileServiceClient
	grants                subjectLookup
	mu                    sync.Mutex
	active                map[string]*activeScan
	queue                 []queuedTask
	queueChanged          chan struct{}
	seats                 chan struct{}
	places                *cityIndex
	tokens                *servicetoken.Manager
	automaticCaptions     bool
	automaticMedia        bool
	automaticVectors      bool
	automaticTranslations bool
	allowParallel         bool
}

// newScanManager creates the bounded scan worker state.
func newScanManager(store *galleryStore, auth browserauth.AuthService, files fileServiceClient, places ...*cityIndex) *scanManager {
	manager := &scanManager{store: store, auth: auth, files: files, active: make(map[string]*activeScan), seats: make(chan struct{}, 2)}
	if len(places) > 0 {
		manager.places = places[0]
	}
	return manager
}

// mountScanRoutes registers start, status, history, and cancellation.
func mountScanRoutes(api huma.API, c galleryController) {
	api = taggedAPI(api, "scans")
	huma.Get(api, "/api/scans/active", c.listActiveScans)
	huma.Post(api, "/api/galleries/{galleryId}/scans", c.startScan)
	huma.Post(api, "/api/galleries/{galleryId}/caption-scans", c.startCaptionScan)
	huma.Post(api, "/api/galleries/{galleryId}/vector-scans", c.startVectorScan)
	huma.Post(api, "/api/galleries/{galleryId}/translations/translate", c.startTranslationScan)
	huma.Get(api, "/api/galleries/{galleryId}/scans", c.listScans)
	huma.Get(api, "/api/scans/{scanId}", c.getScan)
	huma.Delete(api, "/api/scans/{scanId}", c.cancelScan)
}

// startCaptionScan starts a caption-only job for an owner-visible gallery.
func (c galleryController) startCaptionScan(ctx context.Context, input *captionScanInput) (*scanOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	gallery, err := c.ownedGallery(ctx, input.ID, user)
	if err != nil {
		return nil, err
	}
	if gallery.Type != "ALBUM" {
		return nil, huma.Error422UnprocessableEntity("caption scans require an album")
	}
	job, err := c.scans.start(ctx, gallery, user, accessToken(input.Authorization, input.AccessToken), "CAPTION", input.Body.Force)
	if err != nil {
		return nil, err
	}
	if err := c.loadScanMetadataStatus(ctx, &job); err != nil {
		return nil, huma.Error500InternalServerError("scan metadata status lookup failed")
	}
	return &scanOutput{Status: http.StatusAccepted, Body: job}, nil
}

// scanFromRow reads a durable job without materializing credentials.
func scanFromRow(row *sql.Row) (scanJob, string, error) {
	var job scanJob
	var owner string
	var total sql.NullInt64
	var started, finished, summary sql.NullString
	var force, followVector int
	err := row.Scan(&job.ID, &job.GalleryID, &owner, &job.Kind, &job.TriggeredBy, &force, &job.SourceVersion, &followVector, &job.Status, &total,
		&job.ProcessedItems, &job.SuccessfulItems, &job.FailedItems,
		&job.CreatedAt, &started, &finished, &summary)
	job.Force = force != 0
	job.FollowVector = followVector != 0
	if total.Valid {
		value := int(total.Int64)
		job.TotalItems = &value
	}
	if started.Valid {
		job.StartedAt = &started.String
	}
	if finished.Valid {
		job.FinishedAt = &finished.String
	}
	if summary.Valid {
		job.ErrorSummary = &summary.String
	}
	return job, owner, err
}

const scanColumns = `id,gallery_id,requested_by,kind,triggered_by,force,source_version,follow_vector,status,total_items,processed_items,successful_items,failed_items,created_at,started_at,finished_at,error_summary`

// lookupScan enforces same-user polling and hides other users' job IDs.
func (c galleryController) lookupScan(ctx context.Context, id, user string) (scanJob, error) {
	job, owner, err := scanFromRow(c.store.db.QueryRowContext(ctx, `SELECT `+scanColumns+` FROM media_scan_jobs WHERE id=? UNION ALL SELECT `+scanColumns+` FROM vector_scan_jobs WHERE id=? UNION ALL SELECT `+scanColumns+` FROM translation_scan_jobs WHERE id=?`, id, id, id))
	if errors.Is(err, sql.ErrNoRows) || owner != user {
		return scanJob{}, huma.Error404NotFound("scan not found")
	}
	if err != nil {
		return scanJob{}, huma.Error500InternalServerError("scan lookup failed")
	}
	if err := c.loadScanMetadataStatus(ctx, &job); err != nil {
		return scanJob{}, huma.Error500InternalServerError("scan metadata status lookup failed")
	}
	return job, nil
}

// loadScanMetadataStatus counts currently published records for an authorized gallery.
func (c galleryController) loadScanMetadataStatus(ctx context.Context, job *scanJob) error {
	return c.store.db.QueryRowContext(ctx, `SELECT count(gm.path),count(mf.path),
		count(DISTINCT CASE WHEN EXISTS (
			SELECT 1 FROM media_file_tags mt WHERE mt.path=gm.path
		) THEN gm.path END)
		FROM gallery_media gm LEFT JOIN media_files mf ON mf.path=gm.path
		WHERE gm.gallery_id=?`, job.GalleryID).Scan(&job.MetadataStatus.PublishedItems,
		&job.MetadataStatus.MetadataItems, &job.MetadataStatus.TaggedItems)
}

// startScan authorizes the gallery and starts a full scan with the current user JWT.
func (c galleryController) startScan(ctx context.Context, input *galleryIDInput) (*scanOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	gallery, err := c.ownedGallery(ctx, input.ID, user)
	if err != nil {
		return nil, err
	}
	if gallery.Type != "ALBUM" {
		return nil, huma.Error422UnprocessableEntity("media scans require an album")
	}
	job, err := c.scans.start(ctx, gallery, user, accessToken(input.Authorization, input.AccessToken), "MEDIA", false)
	if err != nil {
		return nil, err
	}
	if err := c.loadScanMetadataStatus(ctx, &job); err != nil {
		return nil, huma.Error500InternalServerError("scan metadata status lookup failed")
	}
	return &scanOutput{Status: http.StatusAccepted, Body: job}, nil
}

// listScans returns only jobs initiated by the authenticated owner.
func (c galleryController) listScans(ctx context.Context, input *scanListInput) (*scanListOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	if _, err := c.ownedGallery(ctx, input.ID, user); err != nil {
		return nil, err
	}
	limit := input.Limit
	if limit == 0 {
		limit = 50
	}
	rows, err := c.store.db.QueryContext(ctx, `SELECT `+scanColumns+` FROM (SELECT `+scanColumns+` FROM media_scan_jobs UNION ALL SELECT `+scanColumns+` FROM vector_scan_jobs UNION ALL SELECT `+scanColumns+` FROM translation_scan_jobs) WHERE gallery_id=? AND requested_by=? AND (?='' OR kind=?) ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, input.ID, user, input.Kind, input.Kind, limit, input.Offset)
	if err != nil {
		return nil, huma.Error500InternalServerError("scan history failed")
	}
	defer rows.Close()
	output := &scanListOutput{}
	output.Body.Items = []scanJob{}
	for rows.Next() {
		var job scanJob
		var owner string
		var force, followVector int
		var total sql.NullInt64
		var started, finished, summary sql.NullString
		if err := rows.Scan(&job.ID, &job.GalleryID, &owner, &job.Kind, &job.TriggeredBy, &force, &job.SourceVersion, &followVector, &job.Status, &total,
			&job.ProcessedItems, &job.SuccessfulItems, &job.FailedItems,
			&job.CreatedAt, &started, &finished, &summary); err != nil {
			return nil, huma.Error500InternalServerError("scan history failed")
		}
		job.Force = force != 0
		job.FollowVector = followVector != 0
		if total.Valid {
			value := int(total.Int64)
			job.TotalItems = &value
		}
		if started.Valid {
			job.StartedAt = &started.String
		}
		if finished.Valid {
			job.FinishedAt = &finished.String
		}
		if summary.Valid {
			job.ErrorSummary = &summary.String
		}
		output.Body.Items = append(output.Body.Items, job)
	}
	if rows.Err() != nil {
		return nil, huma.Error500InternalServerError("scan history failed")
	}
	if err := rows.Close(); err != nil {
		return nil, huma.Error500InternalServerError("scan history failed")
	}
	for index := range output.Body.Items {
		if err := c.loadScanMetadataStatus(ctx, &output.Body.Items[index]); err != nil {
			return nil, huma.Error500InternalServerError("scan metadata status lookup failed")
		}
	}
	return output, nil
}

// getScan permits same-user polling and returns the durable job snapshot.
func (c galleryController) getScan(ctx context.Context, input *scanIDInput) (*scanOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	job, err := c.lookupScan(ctx, input.ID, user)
	if err != nil {
		return nil, err
	}
	if _, err := c.ownedGallery(ctx, job.GalleryID, user); err != nil {
		return nil, err
	}
	c.scans.renew(job.GalleryID, job.ID, accessToken(input.Authorization, input.AccessToken))
	return &scanOutput{Status: http.StatusOK, Body: job}, nil
}

// cancelScan stops active work and keeps its previous published metadata.
func (c galleryController) cancelScan(ctx context.Context, input *scanIDInput) (*scanOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	job, err := c.lookupScan(ctx, input.ID, user)
	if err != nil {
		return nil, err
	}
	if _, err := c.ownedGallery(ctx, job.GalleryID, user); err != nil {
		return nil, err
	}
	c.scans.cancel(job.GalleryID, job.ID)
	return &scanOutput{Status: http.StatusOK, Body: job}, nil
}

// start verifies current source access, stores a scoped grant, then queues the job.
func (m *scanManager) start(ctx context.Context, gallery galleryRecord, user, token, kind string, force bool) (scanJob, error) {
	galleryID := gallery.ID
	m.mu.Lock()
	if active := m.active[galleryID]; active != nil {
		m.mu.Unlock()
		return scanJob{}, huma.Error409Conflict("gallery scan already active")
	}
	m.mu.Unlock()
	job := scanJob{ID: uuid.NewString(), GalleryID: galleryID, SourceVersion: gallery.UpdatedAt, Kind: kind, TriggeredBy: user, Force: force, Status: "PENDING", CreatedAt: timestamp()}
	_, err := m.store.db.Exec(`INSERT INTO media_scan_jobs(id,gallery_id,requested_by,triggered_by,kind,force,source_version,status,created_at) VALUES(?,?,?,?,?,?,?,?,?)`, job.ID, galleryID, user, user, job.Kind, force, job.SourceVersion, job.Status, job.CreatedAt)
	if err != nil {
		return scanJob{}, huma.Error500InternalServerError("scan creation failed")
	}
	paths, err := m.discoverWithToken(ctx, token, job, gallery)
	if err != nil {
		_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
		return scanJob{}, huma.Error422UnprocessableEntity("source folder is not accessible")
	}
	if kind == "CAPTION" {
		candidates, candidateErr := m.captionPaths(ctx, galleryID, force)
		if candidateErr != nil {
			_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
			return scanJob{}, huma.Error500InternalServerError("caption source lookup failed")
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
	}
	deleted := []string(nil)
	if kind == "MEDIA" {
		deleted, err = m.confirmDeletedWithToken(ctx, job, paths, token)
		if err != nil {
			_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
			return scanJob{}, huma.Error422UnprocessableEntity("source folder access could not be confirmed")
		}
	}
	grant := ""
	if len(paths) > 0 {
		grant, err = m.issueCaptionGrant(ctx, job, token, paths)
		if err != nil {
			_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
			return scanJob{}, huma.Error503ServiceUnavailable("source access grant unavailable")
		}
	}
	if err := m.saveCaptionGrant(ctx, job, grant, paths); err != nil {
		if grant != "" {
			go m.cleanCaptionGrant(job.ID, grant, time.Now().Add(captionJobLifetime))
		}
		_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
		return scanJob{}, huma.Error500InternalServerError("source access grant could not be saved")
	}
	if kind == "MEDIA" {
		if err := m.saveDeletedPaths(ctx, job.ID, deleted); err != nil {
			if grant != "" {
				go m.cleanCaptionGrant(job.ID, grant, time.Now().Add(captionJobLifetime))
			}
			_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, job.ID)
			return scanJob{}, huma.Error500InternalServerError("scan deletion manifest could not be saved")
		}
	}
	total := len(paths)
	job.TotalItems = &total
	queued, err := m.enqueueTask(queuedTask{job: job, user: user})
	if err != nil {
		m.discardPreparedJob(job.ID)
		return scanJob{}, huma.Error429TooManyRequests("scan queue full")
	}
	return queued, nil
}

// discardPreparedJob revokes a pre-issued grant when queue insertion fails.
func (m *scanManager) discardPreparedJob(jobID string) {
	grant, _ := m.captionJobGrant(context.Background(), jobID)
	_, _ = m.store.db.Exec(`DELETE FROM media_scan_jobs WHERE id=?`, jobID)
	if grant != "" {
		go m.cleanCaptionGrant(jobID, grant, time.Now().Add(captionJobLifetime))
	}
}

// cleanJobGrant revokes a queued job's authorization when user work supersedes it.
func (m *scanManager) cleanJobGrant(jobID string) {
	grant, err := m.captionJobGrant(context.Background(), jobID)
	if err == nil {
		m.cleanCaptionGrant(jobID, grant, time.Now().Add(captionJobLifetime))
	}
}

// renew replaces only the active job's volatile token after same-user validation.
func (m *scanManager) renew(galleryID, jobID, token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if active := m.active[galleryID]; active != nil && active.jobID == jobID {
		active.token = token
	}
}

// cancel signals the exact active job; the worker persists terminal status.
func (m *scanManager) cancel(galleryID, jobID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if active := m.active[galleryID]; active != nil && active.jobID == jobID {
		active.cancel()
		return
	}
	for index := range m.queue {
		if m.queue[index].job.ID == jobID {
			task := m.queue[index]
			m.queue = append(m.queue[:index], m.queue[index+1:]...)
			m.failQueuedTask(task.job, "cancelled before execution")
			if task.job.Kind != "VECTOR" && task.job.Kind != "TRANSLATION" {
				go m.cleanJobGrant(task.job.ID)
			}
			return
		}
	}
}

// currentToken reads the latest same-user credential without logging it.
func (m *scanManager) currentToken(galleryID, jobID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if active := m.active[galleryID]; active != nil && active.jobID == jobID {
		return active.token
	}
	return ""
}

// scanMedia is one staged, gallery-scoped source record.
type scanMedia struct {
	Path          string
	Type          string
	Width, Height *int
	LivePath      *string
	Caption       *string
	Tags          []scanTag
}

// scanTag is a normalized source or generated media-type association.
type scanTag struct {
	Category string `json:"category"`
	Value    string `json:"value"`
	Search   string `json:"-"`
}

// scanMediaFromSource converts one authorized File Service result into source tags.
func scanMediaFromSource(info sourceMetadata, places *cityIndex) scanMedia {
	item := scanMedia{Path: info.Path, Type: info.MediaType, Width: info.Width, Height: info.Height}
	item.Tags = append(item.Tags, scanTag{Category: "MEDIA_TYPE", Value: info.MediaType})
	if extension := strings.TrimPrefix(filepath.Ext(info.Path), "."); extension != "" {
		item.Tags = append(item.Tags, scanTag{Category: "FILE_TYPE", Value: strings.ToUpper(extension)})
	}
	for _, tag := range info.Tags {
		if tag.Category != "" && tag.Value != "" && len(tag.Category) <= 64 && len(tag.Value) <= 256 {
			item.Tags = append(item.Tags, scanTag{Category: tag.Category, Value: tag.Value})
		}
	}
	if info.Location != nil {
		if city, found := places.nearestCity(info.Location.Latitude, info.Location.Longitude); found {
			item.Tags = append(item.Tags, scanTag{Category: "LOCATION", Value: city.name, Search: city.search})
		}
	}
	return item
}

// run reads the queued path grant, extracts metadata, then atomically publishes success.
func (m *scanManager) run(ctx context.Context, job scanJob, user string) {
	defer m.release(job)
	_, _ = m.store.db.Exec(`UPDATE media_scan_jobs SET status='DISCOVERING',started_at=? WHERE id=?`, timestamp(), job.ID)
	g, err := m.store.galleryByID(ctx, job.GalleryID)
	if err != nil || g.OwnerID != user {
		m.finish(job.ID, "FAILED", "gallery unavailable")
		return
	}
	paths, err := m.captionJobPaths(ctx, job.ID)
	if err != nil {
		m.finish(job.ID, "FAILED", "scan source manifest unavailable")
		return
	}
	if len(paths) > 10000 {
		m.finish(job.ID, "FAILED", "gallery exceeds scan limit")
		return
	}
	grant, err := m.captionJobGrant(ctx, job.ID)
	if len(paths) > 0 && err != nil {
		m.finish(job.ID, "FAILED", "source access grant unavailable")
		return
	}
	defer func() {
		if grant != "" {
			go m.cleanCaptionGrant(job.ID, grant, time.Now().Add(captionJobLifetime))
		}
	}()
	deleted, err := m.deletedPaths(ctx, job.ID)
	if err != nil {
		m.finish(job.ID, "FAILED", "scan deletion manifest unavailable")
		return
	}
	total := len(paths)
	_, _ = m.store.db.Exec(`UPDATE media_scan_jobs SET status='RUNNING',total_items=? WHERE id=?`, total, job.ID)
	media := make([]scanMedia, 0, total)
	failed := 0
	for index, path := range paths {
		if ctx.Err() != nil {
			m.finish(job.ID, "CANCELLED", "scan cancelled or timed out")
			return
		}
		info, fetchErr := m.processedSourceMetadata(ctx, grant, path)
		if fetchErr != nil {
			failed++
		} else {
			item := scanMediaFromSource(info, m.places)
			enrichLocation(ctx, &item, info, m.places)
			media = append(media, item)
		}
		if index%10 == 9 || index == len(paths)-1 {
			_, _ = m.store.db.Exec(`UPDATE media_scan_jobs SET processed_items=?,successful_items=?,failed_items=? WHERE id=?`, index+1, len(media), failed, job.ID)
		}
	}
	if failed != 0 {
		m.finish(job.ID, "PARTIAL", "some files could not be extracted; previous metadata retained")
		return
	}
	pairLivePhotos(media)
	sourceVersion := job.SourceVersion
	if sourceVersion == "" {
		sourceVersion = g.UpdatedAt
	}
	if err := m.publish(ctx, job, user, sourceVersion, media, deleted); err != nil {
		slog.Error("Moments media metadata publication failed", "scan_id", job.ID, "gallery_id", job.GalleryID, "error", err)
		m.finish(job.ID, "FAILED", "metadata publication failed")
		return
	}
	m.finish(job.ID, "COMPLETED", "")
}

// release frees one finished job's gallery reservation and worker seat.
func (m *scanManager) release(job scanJob) {
	m.mu.Lock()
	automatic, followVector := false, false
	if active := m.active[job.GalleryID]; active != nil && active.jobID == job.ID {
		automatic, followVector = active.automatic, active.followVector
		active.cancel()
		delete(m.active, job.GalleryID)
	}
	m.mu.Unlock()
	<-m.seats
	m.signalQueue()
	var status string
	statusTable := "media_scan_jobs"
	if job.Kind == "VECTOR" {
		statusTable = "vector_scan_jobs"
	} else if job.Kind == "TRANSLATION" {
		statusTable = "translation_scan_jobs"
	}
	if err := m.store.db.QueryRow(`SELECT status FROM `+statusTable+` WHERE id=?`, job.ID).Scan(&status); err != nil {
		slog.Warn("completed Moments scan status unavailable", "job_id", job.ID, "error", err)
		return
	}
	if job.Kind == "MEDIA" && !automatic && status == "COMPLETED" && m.automaticCaptions && m.places != nil && m.places.captionScript != "" {
		var owner string
		if err := m.store.db.QueryRow(`SELECT owner_id FROM galleries WHERE id=?`, job.GalleryID).Scan(&owner); err != nil {
			slog.Warn("uploaded image caption owner unavailable", "gallery_id", job.GalleryID, "error", err)
			return
		}
		if _, err := m.startAutomaticCaption(job.GalleryID, owner, true); err != nil {
			// The hourly background pass will pick up images if another model job
			// is using the worker when the media scan finishes.
			slog.Info("uploaded image captioning deferred", "gallery_id", job.GalleryID, "error", err)
		}
	}
	if job.Kind == "MEDIA" && !automatic && status == "COMPLETED" && m.automaticVectors && (!m.automaticCaptions || m.places == nil || m.places.captionScript == "") && m.places != nil && m.places.embeddingScript != "" {
		var owner string
		if err := m.store.db.QueryRow(`SELECT owner_id FROM galleries WHERE id=?`, job.GalleryID).Scan(&owner); err != nil {
			slog.Warn("uploaded image vector owner unavailable", "gallery_id", job.GalleryID, "error", err)
			return
		}
		if _, err := m.startVector(job.GalleryID, owner, "service"); err != nil {
			slog.Info("uploaded image vectoring deferred", "gallery_id", job.GalleryID, "error", err)
		}
	}
	if job.Kind == "CAPTION" && status == "COMPLETED" && (!automatic || followVector) && m.automaticVectors && m.places != nil && m.places.embeddingScript != "" {
		if _, err := m.startVector(job.GalleryID, m.jobOwner(job.ID), m.jobTrigger(job.ID)); err != nil {
			slog.Warn("caption vectors could not be scheduled", "gallery_id", job.GalleryID, "error", err)
		}
	}
	if job.Kind == "CAPTION" && (status == "COMPLETED" || status == "PARTIAL") && m.automaticTranslations {
		if _, err := m.startTranslation(job.GalleryID, m.jobOwner(job.ID), "service", false); err != nil {
			slog.Warn("caption translations deferred to periodic scan", "gallery_id", job.GalleryID, "error", err)
		}
	}
}

// jobOwner resolves the owner of a completed caption job for its follow-up vector pass.
func (m *scanManager) jobOwner(id string) string {
	var owner string
	if err := m.store.db.QueryRow(`SELECT requested_by FROM media_scan_jobs WHERE id=?`, id).Scan(&owner); err != nil {
		slog.Warn("caption job owner unavailable", "job_id", id, "error", err)
	}
	return owner
}

// jobTrigger preserves the initiating actor when a caption job schedules vector work.
func (m *scanManager) jobTrigger(id string) string {
	var actor string
	if err := m.store.db.QueryRow(`SELECT triggered_by FROM media_scan_jobs WHERE id=?`, id).Scan(&actor); err != nil || actor == "" {
		return "service"
	}
	return actor
}

// confirmDeleted checks only previously linked paths missing from discovery.
func (m *scanManager) confirmDeleted(ctx context.Context, job scanJob, discovered []string) ([]string, error) {
	return m.confirmDeletedWithToken(ctx, job, discovered, m.currentToken(job.GalleryID, job.ID))
}

// confirmDeletedWithToken checks disappeared paths while the initiating token is valid.
func (m *scanManager) confirmDeletedWithToken(ctx context.Context, job scanJob, discovered []string, token string) ([]string, error) {
	seen := make(map[string]bool, len(discovered))
	for _, path := range discovered {
		seen[path] = true
	}
	rows, err := m.store.db.QueryContext(ctx, `SELECT path FROM gallery_media WHERE gallery_id=?`, job.GalleryID)
	if err != nil {
		return nil, err
	}
	var candidates []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if !seen[path] {
			candidates = append(candidates, path)
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, err
	}
	deleted := make([]string, 0, len(candidates))
	for _, path := range candidates {
		missing, err := m.files.missing(ctx, token, path)
		if err != nil {
			return nil, err
		}
		if missing {
			deleted = append(deleted, path)
		}
	}
	return deleted, nil
}

// discover resolves every source through the caller-authorized File Service API.
func (m *scanManager) discover(ctx context.Context, job scanJob, g galleryRecord) ([]string, error) {
	return m.discoverWithToken(ctx, m.currentToken(job.GalleryID, job.ID), job, g)
}

// discoverWithToken resolves all current source files before the access grant is queued.
func (m *scanManager) discoverWithToken(ctx context.Context, token string, job scanJob, g galleryRecord) ([]string, error) {
	seen := map[string]struct{}{}
	appendPaths := func(paths []string) {
		for _, path := range paths {
			seen[path] = struct{}{}
		}
	}
	if g.Type == "ALBUM" {
		paths, err := m.files.listing(ctx, token, g.UploadDirectory.String)
		if err != nil {
			return nil, err
		}
		appendPaths(paths)
	} else {
		rows, err := m.store.db.QueryContext(ctx, `SELECT reference_type,path FROM gallery_references WHERE gallery_id=? ORDER BY reference_type,path`, g.ID)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var kind, path string
			if err := rows.Scan(&kind, &path); err != nil {
				return nil, err
			}
			if kind == "FILE" {
				canonical, err := m.files.stat(ctx, token, path, "file")
				if err != nil {
					missing, probeErr := m.files.missing(ctx, token, path)
					if probeErr != nil || !missing {
						return nil, err
					}
					continue
				}
				seen[canonical] = struct{}{}
			} else {
				paths, err := m.files.listing(ctx, token, path)
				if err != nil {
					return nil, err
				}
				appendPaths(paths)
			}
		}
		if rows.Err() != nil {
			return nil, rows.Err()
		}
	}
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}

// pairLivePhotos marks a same-directory, case-sensitive still/MOV pair.
func pairLivePhotos(media []scanMedia) {
	movies := map[string]string{}
	for _, item := range media {
		if strings.EqualFold(filepath.Ext(item.Path), ".mov") {
			movies[strings.TrimSuffix(item.Path, filepath.Ext(item.Path))] = item.Path
		}
	}
	for index := range media {
		if media[index].Type != "IMAGE" {
			continue
		}
		ext := strings.ToLower(filepath.Ext(media[index].Path))
		if ext != ".heic" && ext != ".heif" && ext != ".jpg" && ext != ".jpeg" {
			continue
		}
		if movie, found := movies[strings.TrimSuffix(media[index].Path, filepath.Ext(media[index].Path))]; found {
			media[index].Type = "LIVE_PHOTO"
			media[index].LivePath = &movie
			media[index].Tags = append(media[index].Tags, scanTag{Category: "MEDIA_TYPE", Value: "LIVE_PHOTO"})
		}
	}
}

// publish reconciles the target gallery's discovered paths in one transaction.
func (m *scanManager) publish(ctx context.Context, job scanJob, user, sourceVersion string, media []scanMedia, deleted []string) error {
	tx, err := m.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner, version string
	if err := tx.QueryRowContext(ctx, `SELECT owner_id,updated_at FROM galleries WHERE id=?`, job.GalleryID).Scan(&owner, &version); err != nil || owner != user || version != sourceVersion {
		return errors.New("gallery source changed during scan")
	}
	for _, item := range media {
		if err := m.store.writeMediaFile(ctx, tx, item); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO gallery_media(gallery_id,path,media_type,live_photo_path) VALUES(?,?,?,?)
			ON CONFLICT(gallery_id,path) DO UPDATE SET media_type=excluded.media_type,live_photo_path=excluded.live_photo_path
			WHERE gallery_media.media_type IS NOT excluded.media_type OR gallery_media.live_photo_path IS NOT excluded.live_photo_path`, job.GalleryID, item.Path, item.Type, item.LivePath); err != nil {
			return err
		}
	}
	for _, path := range deleted {
		if _, err := tx.ExecContext(ctx, `DELETE FROM gallery_media WHERE gallery_id=? AND path=?`, job.GalleryID, path); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_files WHERE path=? AND NOT EXISTS (SELECT 1 FROM gallery_media WHERE path=?)`, path, path); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// finish records a terminal status without persisting a bearer token.
func (m *scanManager) finish(id, status, summary string) {
	var value any
	if summary != "" {
		value = summary
	}
	_, _ = m.store.db.Exec(`UPDATE media_scan_jobs SET status=?,resume_pending=0,finished_at=?,error_summary=? WHERE id=?`, status, timestamp(), value, id)
}
