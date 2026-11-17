package main

import (
	"context"
	"database/sql"
	"errors"
)

// localizedValue returns a current translation and the detected source language.
func (c galleryController) localizedValue(ctx context.Context, id, field, original, language string) (string, string, error) {
	var sourceLanguage string
	var err error
	if field == "value" {
		err = c.store.db.QueryRowContext(ctx, `SELECT language FROM gallery_user_tag_languages WHERE tag_id=?`, id).Scan(&sourceLanguage)
	} else {
		err = c.store.db.QueryRowContext(ctx, `SELECT language FROM gallery_text_languages WHERE gallery_id=? AND field=?`, id, field).Scan(&sourceLanguage)
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	if language == "" || language == sourceLanguage || original == "" {
		return original, sourceLanguage, nil
	}
	var translated, hash, origin string
	if field == "value" {
		err = c.store.db.QueryRowContext(ctx, `SELECT value,source_hash,origin FROM gallery_user_tag_translations WHERE tag_id=? AND language=?`, id, language).Scan(&translated, &hash, &origin)
	} else {
		err = c.store.db.QueryRowContext(ctx, `SELECT value,source_hash,origin FROM gallery_text_translations WHERE gallery_id=? AND field=? AND language=?`, id, field, language).Scan(&translated, &hash, &origin)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return original, sourceLanguage, nil
	}
	if err != nil {
		return "", "", err
	}
	if hash != translationHash(original) && origin == "MODEL" {
		return original, sourceLanguage, nil
	}
	return translated, sourceLanguage, nil
}

// localizeGallery replaces display text while retaining the exact authored values.
func (c galleryController) localizeGallery(ctx context.Context, view *galleryBody, language string) error {
	var err error
	view.Name, view.NameLanguage, err = c.localizedValue(ctx, view.ID, "name", view.OriginalName, language)
	if err != nil {
		return err
	}
	view.Description, view.DescriptionLanguage, err = c.localizedValue(ctx, view.ID, "description", view.OriginalDescription, language)
	if err != nil {
		return err
	}
	for index := range view.Tags {
		tag := &view.Tags[index]
		if tag.Category != "USER" {
			continue
		}
		tag.OriginalValue = tag.Value
		tag.Value, tag.SourceLanguage, err = c.localizedValue(ctx, tag.ID, "value", tag.OriginalValue, language)
		if err != nil {
			return err
		}
	}
	return nil
}
