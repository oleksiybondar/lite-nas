package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"

	"lite-nas/shared/fileaccess"
	"lite-nas/shared/mediametadata"
)

// mediaMetadata retains the established HTTP response type for callers.
type mediaMetadata = mediametadata.Metadata

// mediaMetadataResource authenticates and authorizes every metadata extraction.
func (s *fileService) mediaMetadataResource(writer http.ResponseWriter, request *http.Request, subject fileaccess.Subject) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if request.URL.RawQuery != "" {
		writeError(writer, http.StatusBadRequest, "invalid_query")
		return
	}
	resolved, scope, ok := s.resolveReadScope(writer, request, subject, "/metadata")
	if !ok {
		return
	}
	if !scope.AllowsFile(resolved) {
		decisionError(writer, fileaccess.ErrDenied)
		return
	}
	if err := s.authorizeRead(request.Context(), subject, resolved); err != nil {
		decisionError(writer, err)
		return
	}
	storagePath, err := s.storagePath(resolved)
	if err != nil {
		writeError(writer, http.StatusNotFound, "not_found")
		return
	}
	info, err := os.Stat(storagePath)
	if err != nil || !info.Mode().IsRegular() {
		writeError(writer, http.StatusNotFound, "not_found")
		return
	}
	var data []byte
	if mediametadata.Classify(resolved) == "IMAGE" {
		reader, err := s.readerCommand(request.Context(), subject, resolved)
		if err != nil {
			decisionError(writer, fileaccess.ErrDenied)
			return
		}
		defer reader.Close()
		readData, readErr := io.ReadAll(io.LimitReader(reader, 16<<20))
		if readErr != nil {
			writeError(writer, http.StatusServiceUnavailable, "metadata_unavailable")
			return
		}
		data = readData
	}
	result := mediametadata.Extract(resolved, s.safeContentType(resolved, false), data)
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Cache-Control", "private, no-store")
	writer.Header().Set("X-Content-Type-Options", "nosniff")
	_ = json.NewEncoder(writer).Encode(result)
}
