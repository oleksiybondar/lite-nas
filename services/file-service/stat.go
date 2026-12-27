package main

import (
	"net/http"
	"os"
	"strconv"
	"syscall"

	"lite-nas/shared/fileaccess"
)

// statResource reads source identity or removes one authorized regular file.
func (s *fileService) statResource(writer http.ResponseWriter, request *http.Request, subject fileaccess.Subject) {
	if request.Method == http.MethodDelete {
		query := request.URL.RawQuery
		if query != "" && query != "owner=caller" {
			writeError(writer, http.StatusBadRequest, "invalid_query")
			return
		}
		s.deletePath(writer, request, subject, "/stat", true, query == "owner=caller")
		return
	}
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if request.URL.RawQuery != "" {
		writeError(writer, http.StatusBadRequest, "invalid_query")
		return
	}
	resolved, scope, ok := s.resolveReadScope(writer, request, subject, "/stat")
	if !ok {
		return
	}
	storagePath, err := s.storagePath(resolved)
	if err != nil {
		writeError(writer, http.StatusNotFound, "not_found")
		return
	}
	info, err := os.Stat(storagePath)
	if err != nil {
		writeError(writer, http.StatusNotFound, "not_found")
		return
	}
	kind := ""
	if info.IsDir() && scope.AllowsDirectory(resolved) {
		kind = "directory"
	} else if info.Mode().IsRegular() && scope.AllowsFile(resolved) {
		kind = "file"
	}
	if kind == "" {
		decisionError(writer, fileaccess.ErrDenied)
		return
	}
	if err := s.authorizeRead(request.Context(), subject, resolved); err != nil {
		decisionError(writer, err)
		return
	}
	writeJSON(writer, http.StatusOK, struct {
		Path          string `json:"path"`
		Kind          string `json:"kind"`
		OwnedByCaller bool   `json:"ownedByCaller"`
	}{Path: resolved, Kind: kind, OwnedByCaller: ownedByFileCaller(info, subject)})
}

// ownedByFileCaller compares the filesystem owner to the resolved Unix identity.
func ownedByFileCaller(info os.FileInfo, subject fileaccess.Subject) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && strconv.FormatUint(uint64(stat.Uid), 10) == subject.UID
}
