package main

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// translationValue describes one saved target language and its review state.
type translationValue struct {
	Field       string `json:"field"`
	Language    string `json:"language"`
	Value       string `json:"value"`
	Origin      string `json:"origin"`
	NeedsReview bool   `json:"needsReview"`
}

// galleryTranslationsOutput returns source text and all saved target values.
type galleryTranslationsOutput struct {
	Body struct {
		Name                string             `json:"name"`
		Description         string             `json:"description"`
		NameLanguage        string             `json:"nameLanguage"`
		DescriptionLanguage string             `json:"descriptionLanguage"`
		Translations        []translationValue `json:"translations"`
	}
}

// manualGalleryTranslationInput validates one supported target language and edit body.
type manualGalleryTranslationInput struct {
	GalleryAuth
	ID       string `path:"galleryId" format:"uuid"`
	Language string `path:"language" enum:"en,uk,da"`
	Body     struct {
		Name        *string `json:"name,omitempty" maxLength:"160"`
		Description *string `json:"description,omitempty" maxLength:"4000"`
	}
}

// manualTagTranslationInput validates a tag-local manual correction.
type manualTagTranslationInput struct {
	GalleryAuth
	ID       string `path:"galleryId" format:"uuid"`
	TagID    string `path:"tagId" format:"uuid"`
	Language string `path:"language" enum:"en,uk,da"`
	Body     struct {
		Value string `json:"value" required:"true" minLength:"1" maxLength:"160"`
	}
}

// tagTranslationsOutput lists one tag's original and saved language variants.
type tagTranslationsOutput struct {
	Body struct {
		Value          string             `json:"value"`
		SourceLanguage string             `json:"sourceLanguage"`
		Translations   []translationValue `json:"translations"`
	}
}

// manualTranslationOutput confirms the saved value and provenance.
type manualTranslationOutput struct{ Body translationValue }

// mountTranslationRoutes adds visible translations and owner-only manual corrections.
func mountTranslationRoutes(api huma.API, c galleryController) {
	api = taggedAPI(api, "translations")
	huma.Get(api, "/api/galleries/{galleryId}/translations", c.listTranslations)
	huma.Get(api, "/api/galleries/{galleryId}/user-tags/{tagId}/translations", c.listTagTranslations)
	huma.Put(api, "/api/galleries/{galleryId}/translations/{language}", c.putGalleryTranslation)
	huma.Put(api, "/api/galleries/{galleryId}/user-tags/{tagId}/translations/{language}", c.putTagTranslation)
}

// listTagTranslations exposes a visible gallery tag's source and corrected values.
func (c galleryController) listTagTranslations(ctx context.Context, input *userTagIDInput) (*tagTranslationsOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	if _, err := c.visibleGallery(ctx, input.ID, user); err != nil {
		return nil, err
	}
	output := &tagTranslationsOutput{}
	if err := c.store.db.QueryRowContext(ctx, `SELECT value FROM gallery_user_tags WHERE id=? AND gallery_id=?`, input.TagID, input.ID).Scan(&output.Body.Value); errors.Is(err, sql.ErrNoRows) {
		return nil, huma.Error404NotFound("user tag not found")
	} else if err != nil {
		return nil, huma.Error500InternalServerError("tag lookup failed")
	}
	_ = c.store.db.QueryRowContext(ctx, `SELECT language FROM gallery_user_tag_languages WHERE tag_id=?`, input.TagID).Scan(&output.Body.SourceLanguage)
	output.Body.Translations = []translationValue{}
	rows, err := c.store.db.QueryContext(ctx, `SELECT field,language,value,origin,needs_review FROM gallery_user_tag_translations WHERE tag_id=? ORDER BY language`, input.TagID)
	if err != nil {
		return nil, huma.Error500InternalServerError("tag translation lookup failed")
	}
	defer rows.Close()
	for rows.Next() {
		var value translationValue
		if err := rows.Scan(&value.Field, &value.Language, &value.Value, &value.Origin, &value.NeedsReview); err != nil {
			return nil, huma.Error500InternalServerError("tag translation lookup failed")
		}
		output.Body.Translations = append(output.Body.Translations, value)
	}
	if err := rows.Err(); err != nil {
		return nil, huma.Error500InternalServerError("tag translation lookup failed")
	}
	return output, nil
}

// listTranslations loads record-local source and translated gallery text.
func (c galleryController) listTranslations(ctx context.Context, input *galleryIDInput) (*galleryTranslationsOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	g, err := c.visibleGallery(ctx, input.ID, user)
	if err != nil {
		return nil, err
	}
	output := &galleryTranslationsOutput{}
	output.Body.Name, output.Body.Description = g.Name, g.Description
	output.Body.Translations = []translationValue{}
	rows, err := c.store.db.QueryContext(ctx, `SELECT field,language,value,origin,needs_review FROM gallery_text_translations WHERE gallery_id=? ORDER BY field,language`, input.ID)
	if err != nil {
		return nil, huma.Error500InternalServerError("translation lookup failed")
	}
	for rows.Next() {
		var value translationValue
		if err := rows.Scan(&value.Field, &value.Language, &value.Value, &value.Origin, &value.NeedsReview); err != nil {
			_ = rows.Close()
			return nil, huma.Error500InternalServerError("translation lookup failed")
		}
		output.Body.Translations = append(output.Body.Translations, value)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, huma.Error500InternalServerError("translation lookup failed")
	}
	_ = c.store.db.QueryRowContext(ctx, `SELECT language FROM gallery_text_languages WHERE gallery_id=? AND field='name'`, input.ID).Scan(&output.Body.NameLanguage)
	_ = c.store.db.QueryRowContext(ctx, `SELECT language FROM gallery_text_languages WHERE gallery_id=? AND field='description'`, input.ID).Scan(&output.Body.DescriptionLanguage)
	return output, nil
}

// putGalleryTranslation saves one or both language variants as manual values.
func (c galleryController) putGalleryTranslation(ctx context.Context, input *manualGalleryTranslationInput) (*galleryTranslationsOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	g, err := c.ownedGallery(ctx, input.ID, user)
	if err != nil {
		return nil, err
	}
	if input.Body.Name == nil && input.Body.Description == nil {
		return nil, huma.Error422UnprocessableEntity("name or description is required")
	}
	for _, field := range []struct {
		name, source string
		value        *string
	}{{"name", g.Name, input.Body.Name}, {"description", g.Description, input.Body.Description}} {
		if field.value == nil {
			continue
		}
		value := strings.TrimSpace(*field.value)
		if field.name == "name" && value == "" {
			return nil, huma.Error422UnprocessableEntity("name is required")
		}
		var sourceLanguage string
		err := c.store.db.QueryRowContext(ctx, `SELECT language FROM gallery_text_languages WHERE gallery_id=? AND field=?`, input.ID, field.name).Scan(&sourceLanguage)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, huma.Error500InternalServerError("source language lookup failed")
		}
		if sourceLanguage == input.Language {
			return nil, huma.Error422UnprocessableEntity("edit the original through gallery settings")
		}
		_, err = c.store.db.ExecContext(ctx, `INSERT INTO gallery_text_translations(gallery_id,field,language,value,origin,source_hash,needs_review,updated_at) VALUES(?,?,?,?,'MANUAL',?,0,?) ON CONFLICT(gallery_id,field,language) DO UPDATE SET value=excluded.value,origin='MANUAL',source_hash=excluded.source_hash,model_id=NULL,needs_review=0,updated_at=excluded.updated_at`, input.ID, field.name, input.Language, value, translationHash(field.source), timestamp())
		if err != nil {
			return nil, huma.Error500InternalServerError("translation save failed")
		}
	}
	return c.listTranslations(ctx, &galleryIDInput{GalleryAuth: input.GalleryAuth, ID: input.ID})
}

// putTagTranslation preserves a manual tag correction in one language.
func (c galleryController) putTagTranslation(ctx context.Context, input *manualTagTranslationInput) (*manualTranslationOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	if _, err := c.ownedGallery(ctx, input.ID, user); err != nil {
		return nil, err
	}
	var source string
	if err := c.store.db.QueryRowContext(ctx, `SELECT value FROM gallery_user_tags WHERE id=? AND gallery_id=?`, input.TagID, input.ID).Scan(&source); errors.Is(err, sql.ErrNoRows) {
		return nil, huma.Error404NotFound("user tag not found")
	} else if err != nil {
		return nil, huma.Error500InternalServerError("user tag lookup failed")
	}
	value := strings.TrimSpace(input.Body.Value)
	if value == "" {
		return nil, huma.Error422UnprocessableEntity("tag value is required")
	}
	var sourceLanguage string
	_ = c.store.db.QueryRowContext(ctx, `SELECT language FROM gallery_user_tag_languages WHERE tag_id=?`, input.TagID).Scan(&sourceLanguage)
	if sourceLanguage == input.Language {
		return nil, huma.Error422UnprocessableEntity("edit the original through user tags")
	}
	_, err = c.store.db.ExecContext(ctx, `INSERT INTO gallery_user_tag_translations(tag_id,field,language,value,origin,source_hash,needs_review,updated_at) VALUES(?,'value',?,?,'MANUAL',?,0,?) ON CONFLICT(tag_id,field,language) DO UPDATE SET value=excluded.value,origin='MANUAL',source_hash=excluded.source_hash,model_id=NULL,needs_review=0,updated_at=excluded.updated_at`, input.TagID, input.Language, value, translationHash(source), timestamp())
	if err != nil {
		return nil, huma.Error500InternalServerError("tag translation save failed")
	}
	return &manualTranslationOutput{Body: translationValue{Field: "value", Language: input.Language, Value: value, Origin: "MANUAL"}}, nil
}
