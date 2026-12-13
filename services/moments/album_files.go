package main

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"lite-nas/shared/fileaccess"
)

// albumFileInput names the exact original to remove from an album.
type albumFileInput struct {
	GalleryAuth
	ID   string `path:"galleryId" format:"uuid"`
	Body struct {
		Path string `json:"path" minLength:"2" maxLength:"4096"`
	}
}

// albumFileRelativePath verifies containment beneath the album's upload directory.
func albumFileRelativePath(gallery galleryRecord, path string) (string, bool) {
	root := gallery.UploadDirectory.String
	if gallery.Type != "ALBUM" || !gallery.UploadDirectory.Valid || fileaccess.ValidateHostPath(root) != nil ||
		root == "/" || fileaccess.ValidateHostPath(path) != nil {
		return "", false
	}
	relative, within := strings.CutPrefix(path, root+"/")
	return relative, within && relative != ""
}

// albumUploaderPath matches the direct per-user upload directory used by Moments.
func albumUploaderPath(gallery galleryRecord, user, path string) bool {
	relative, matches := albumFileRelativePath(gallery, path)
	folder, filename, direct := strings.Cut(relative, "/")
	return matches && direct && folder == user && filename != "" && !strings.Contains(filename, "/")
}

// authorizeAlbumUploader checks the photo's current Unix owner through File Service.
func (c galleryController) authorizeAlbumUploader(ctx context.Context, gallery galleryRecord, user, token, path string) error {
	if !albumUploaderPath(gallery, user, path) {
		return huma.Error403Forbidden("album owner or photo owner required")
	}
	var info sourceStat
	if err := c.files.get(ctx, token, "/stat", path, "", &info); err != nil {
		return err
	}
	if info.Path != path || info.Kind != "file" || !info.OwnedByCaller {
		return huma.Error403Forbidden("album owner or photo owner required")
	}
	return nil
}

// deleteAlbumFile removes one original through the caller's File Service authority,
// then clears derived data for that physical path from every gallery.
func (c galleryController) deleteAlbumFile(ctx context.Context, input *albumFileInput) (*noContent, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	gallery, err := c.visibleGallery(ctx, input.ID, user)
	if err != nil {
		return nil, err
	}
	path := input.Body.Path
	if _, within := albumFileRelativePath(gallery, path); !within {
		return nil, huma.Error404NotFound("file not found in album")
	}
	token := accessToken(input.Authorization, input.AccessToken)
	query := ""
	if gallery.OwnerID != user {
		if err := c.authorizeAlbumUploader(ctx, gallery, user, token, path); err != nil {
			return nil, err
		}
		query = "owner=caller"
	}

	tx, err := c.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, huma.Error500InternalServerError("could not prepare album file removal")
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT updated_at FROM galleries WHERE id=?`, gallery.ID).Scan(&current); err != nil || current != gallery.UpdatedAt {
		return nil, huma.Error409Conflict("album changed during file removal")
	}
	// The originating scan must see a changed gallery version and avoid publishing stale rows.
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{
			`UPDATE galleries SET updated_at=? WHERE id=? OR id IN (SELECT gallery_id FROM gallery_media WHERE path=? OR live_photo_path=?)`,
			[]any{timestamp(), gallery.ID, path, path},
		},
		{`UPDATE gallery_media SET live_photo_path=NULL, media_type='IMAGE' WHERE live_photo_path=?`, []any{path}},
		{`DELETE FROM gallery_media WHERE path=?`, []any{path}},
		{`DELETE FROM gallery_references WHERE reference_type='FILE' AND path=?`, []any{path}},
		{`DELETE FROM media_files WHERE path=?`, []any{path}},
	} {
		if _, err := tx.ExecContext(ctx, statement.query, statement.args...); err != nil {
			return nil, huma.Error500InternalServerError("could not prepare album metadata cleanup")
		}
	}

	response, err := c.files.requestSource(ctx, http.MethodDelete, "Bearer", token, "/stat", path, query)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusNoContent:
	case http.StatusNotFound:
		if gallery.OwnerID != user {
			return nil, huma.Error404NotFound("file not found in album")
		}
		missing, err := c.files.missing(ctx, token, path)
		if err != nil || !missing {
			return nil, huma.Error404NotFound("file not found in album")
		}
	case http.StatusUnauthorized:
		return nil, huma.Error401Unauthorized("source token rejected")
	case http.StatusForbidden:
		return nil, huma.Error403Forbidden("File Service denied deletion")
	case http.StatusBadRequest, http.StatusConflict:
		return nil, huma.Error409Conflict("File Service could not delete the file")
	default:
		return nil, huma.Error503ServiceUnavailable("File Service unavailable")
	}
	if err := tx.Commit(); err != nil {
		return nil, huma.Error500InternalServerError("file removed but album metadata cleanup failed")
	}
	return &noContent{}, nil
}

// imageAIGallery keeps whole-gallery jobs owner-only while a friend can submit
// one currently readable photo they own in their personal album upload folder.
func (c galleryController) imageAIGallery(ctx context.Context, galleryID, user, token, path string) (galleryRecord, error) {
	if path == "" {
		return c.ownedGallery(ctx, galleryID, user)
	}
	gallery, err := c.visibleGallery(ctx, galleryID, user)
	if err != nil {
		return galleryRecord{}, err
	}
	if gallery.OwnerID != user {
		if err := c.authorizeAlbumUploader(ctx, gallery, user, token, path); err != nil {
			return galleryRecord{}, err
		}
	}
	if _, within := albumFileRelativePath(gallery, path); within {
		if err := c.ensureAlbumAIImage(ctx, gallery, token, path); err != nil {
			return galleryRecord{}, err
		}
	} else if err := c.authorizeImageAI(ctx, galleryID, token, path); err != nil {
		return galleryRecord{}, err
	}
	return gallery, nil
}

// ensureAlbumAIImage records a readable still image when metadata scanning
// has not registered this upload yet. Existing metadata is preserved.
func (c galleryController) ensureAlbumAIImage(ctx context.Context, gallery galleryRecord, token, path string) error {
	info, err := c.files.metadata(ctx, token, path)
	if err != nil || info.MediaType != "IMAGE" {
		return huma.Error404NotFound("image is not readable")
	}
	tx, err := c.store.db.BeginTx(ctx, nil)
	if err != nil {
		return huma.Error500InternalServerError("image registration failed")
	}
	defer tx.Rollback()
	var current string
	if err := tx.QueryRowContext(ctx, `SELECT updated_at FROM galleries WHERE id=?`, gallery.ID).Scan(&current); err != nil || current != gallery.UpdatedAt {
		return huma.Error409Conflict("album changed during image registration")
	}
	var linked bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM gallery_media WHERE gallery_id=? AND path=?
		AND media_type IN ('IMAGE','LIVE_PHOTO'))`, gallery.ID, path).Scan(&linked); err != nil {
		return huma.Error500InternalServerError("image registration failed")
	}
	if linked {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO media_files(path,media_type) VALUES(?,'IMAGE') ON CONFLICT(path) DO NOTHING`, path); err != nil {
		return huma.Error500InternalServerError("image registration failed")
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO gallery_media(gallery_id,path,media_type) VALUES(?,?,'IMAGE')`, gallery.ID, path); err != nil {
		return huma.Error500InternalServerError("image registration failed")
	}
	if _, err := tx.ExecContext(ctx, `UPDATE galleries SET updated_at=? WHERE id=?`, timestamp(), gallery.ID); err != nil {
		return huma.Error500InternalServerError("image registration failed")
	}
	if err := tx.Commit(); err != nil {
		return huma.Error500InternalServerError("image registration failed")
	}
	return nil
}

// authorizeQueuedImage checks the gallery and membership after the job leaves the queue.
func (c galleryController) authorizeQueuedImage(ctx context.Context, galleryID, user, path string) error {
	gallery, err := c.visibleGallery(ctx, galleryID, user)
	if err != nil {
		return err
	}
	if gallery.OwnerID != user && !albumUploaderPath(gallery, user, path) {
		return huma.Error403Forbidden("photo owner required")
	}
	var linked bool
	err = c.store.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM gallery_media WHERE gallery_id=? AND path=?
		AND media_type IN ('IMAGE','LIVE_PHOTO'))`, galleryID, path).Scan(&linked)
	if err != nil || !linked {
		return huma.Error404NotFound("image not found in gallery")
	}
	return nil
}

// authorizeScanRequester keeps polling and cancellation scoped to one requester's job.
func (c galleryController) authorizeScanRequester(ctx context.Context, job scanJob, user string) error {
	gallery, err := c.visibleGallery(ctx, job.GalleryID, user)
	if err != nil || gallery.OwnerID == user {
		return err
	}
	var query string
	switch job.Kind {
	case "CAPTION":
		query = `SELECT source_path FROM media_scan_jobs WHERE id=?`
	case "TRANSLATION":
		query = `SELECT source_path FROM translation_scan_jobs WHERE id=?`
	default:
		return huma.Error403Forbidden("gallery owner required")
	}
	var path string
	if err := c.store.db.QueryRowContext(ctx, query, job.ID).Scan(&path); err != nil || !albumUploaderPath(gallery, user, path) {
		return huma.Error403Forbidden("photo owner required")
	}
	return nil
}
