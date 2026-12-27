// Package mediametadata extracts the existing source-backed Moments media fields.
package mediametadata

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"path/filepath"
	"strings"
)

// Tag is one selected source-backed value extracted from a media file.
type Tag struct {
	Category string `json:"category"`
	Value    string `json:"value"`
}

// Metadata is the source response consumed by Moments scans and uploads.
type Metadata struct {
	Path        string    `json:"path"`
	MediaType   string    `json:"mediaType"`
	ContentType string    `json:"contentType"`
	Width       *int      `json:"width"`
	Height      *int      `json:"height"`
	Location    *Location `json:"location,omitempty"`
	Tags        []Tag     `json:"tags"`
}

// Classify distinguishes source media classes without claiming a Live Photo pair.
func Classify(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".heif", ".tif", ".tiff", ".bmp":
		return "IMAGE"
	case ".mov", ".mp4", ".m4v", ".avi", ".mkv", ".webm", ".ogv", ".mpeg", ".mpg":
		return "VIDEO"
	case ".mp3", ".wav", ".m4a", ".aac", ".flac", ".ogg":
		return "AUDIO"
	default:
		return "OTHER"
	}
}

// Extract returns the existing metadata fields from at most the first 16 MiB of source bytes.
// Callers authorize the source path before reading or passing its bytes here.
func Extract(path, contentType string, data []byte) Metadata {
	result := Metadata{Path: path, MediaType: Classify(path), ContentType: contentType, Tags: []Tag{}}
	if result.MediaType != "IMAGE" {
		return result
	}
	imageInfo, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil {
		result.Width, result.Height = &imageInfo.Width, &imageInfo.Height
	}
	exif := jpegEXIFPayload(data)
	result.Tags = tiffEXIFTags(exif)
	result.Location = tiffGPSLocation(exif)
	return result
}
