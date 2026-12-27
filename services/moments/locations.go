package main

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
)

// listLocationsInput bounds each page and prefix accepted by the suggestions route.
type listLocationsInput struct {
	GalleryAuth
	Prefix string `query:"prefix" maxLength:"160"`
	Limit  int    `query:"limit" default:"25" minimum:"1" maximum:"100"`
	Offset int    `query:"offset" default:"0" minimum:"0" maximum:"100000"`
}

// locationsOutput returns one ordered page of visible location names.
type locationsOutput struct {
	Body struct {
		Items   []string `json:"items"`
		HasMore bool     `json:"hasMore"`
	}
}

// listLocations suggests only place tags attached to galleries visible to the caller.
func (c galleryController) listLocations(ctx context.Context, input *listLocationsInput) (*locationsOutput, error) {
	user, err := c.userID(input.GalleryAuth)
	if err != nil {
		return nil, err
	}
	limit := input.Limit
	if limit == 0 {
		limit = 25
	}
	key := searchKey(input.Prefix)
	rows, err := c.store.db.QueryContext(ctx, `SELECT DISTINCT t.value
		FROM tags t
		JOIN media_file_tags mt ON mt.tag_id=t.id
		JOIN gallery_media gm ON gm.path=mt.path
		JOIN galleries g ON g.id=gm.gallery_id
		WHERE t.category='LOCATION' AND substr(t.search_key,1,length(?))=?
		AND (g.owner_id=? OR g.visibility='PUBLIC' OR EXISTS (
			SELECT 1 FROM gallery_shares s WHERE s.gallery_id=g.id AND s.user_id=?))
		ORDER BY t.value COLLATE NOCASE, t.value LIMIT ? OFFSET ?`, key, key, user, user, limit+1, input.Offset)
	if err != nil {
		return nil, huma.Error500InternalServerError("location lookup failed")
	}
	defer rows.Close()
	output := &locationsOutput{}
	output.Body.Items = []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, huma.Error500InternalServerError("location lookup failed")
		}
		if len(output.Body.Items) == limit {
			output.Body.HasMore = true
			break
		}
		output.Body.Items = append(output.Body.Items, name)
	}
	if err := rows.Err(); err != nil {
		return nil, huma.Error500InternalServerError("location lookup failed")
	}
	return output, nil
}
