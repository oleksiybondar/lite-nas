package backuprestore

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// Metadata identifies the snapshot and the authenticated caller that created it.
type Metadata struct {
	Application  string   `json:"application"`
	Version      string   `json:"version"`
	RestartUnits []string `json:"restart_units,omitempty"`
	Name         string   `json:"name,omitempty"`
	Description  string   `json:"description,omitempty"`
	CreatedAt    string   `json:"created_at"`
	CreatedBy    string   `json:"created_by"`
}

// WriteArchive captures selected host paths for file plugins.
// UFW snapshots require a configured plugin through Store.BackupWithMetadata.
func WriteArchive(writer io.Writer, spec Spec) error {
	return (Store{}).writeArchive(writer, spec, nil)
}

// writeArchive includes metadata when creating a stored version.
func (store Store) writeArchive(writer io.Writer, spec Spec, metadata *Metadata) error {
	gzipWriter := gzip.NewWriter(writer)
	tarWriter := tar.NewWriter(gzipWriter)
	seen := make(map[string]bool)
	var totalSize int64
	if metadata != nil {
		content, err := json.Marshal(metadata)
		if err != nil {
			return err
		}
		if err := tarWriter.WriteHeader(&tar.Header{Name: "metadata.json", Mode: 0o600, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		if _, err := tarWriter.Write(content); err != nil {
			return err
		}
	}
	if spec.Plugin == "ufw" {
		content, err := store.UFW.Export()
		if err != nil {
			_ = tarWriter.Close()
			_ = gzipWriter.Close()
			return err
		}
		if err := tarWriter.WriteHeader(&tar.Header{Name: "ufw.json", Mode: 0o600, Size: int64(len(content)), Typeflag: tar.TypeReg}); err != nil {
			_ = tarWriter.Close()
			_ = gzipWriter.Close()
			return err
		}
		if _, err := tarWriter.Write(content); err != nil {
			_ = tarWriter.Close()
			_ = gzipWriter.Close()
			return err
		}
	} else {
		archivedSelections := 0
		for _, selection := range spec.Selections {
			if selection.Optional {
				if _, err := os.Lstat(store.hostPath(selection.Path)); os.IsNotExist(err) {
					continue
				} else if err != nil {
					_ = tarWriter.Close()
					_ = gzipWriter.Close()
					return err
				}
			}
			if err := store.archivePath(tarWriter, selection.Path, selection.Directory, seen, &totalSize); err != nil {
				_ = tarWriter.Close()
				_ = gzipWriter.Close()
				return err
			}
			archivedSelections++
		}
		if archivedSelections == 0 {
			_ = tarWriter.Close()
			_ = gzipWriter.Close()
			return fmt.Errorf("no selected paths exist")
		}
	}
	if spec.SourcePath != "" {
		if err := store.archivePath(tarWriter, spec.SourcePath, false, seen, &totalSize); err != nil {
			_ = tarWriter.Close()
			_ = gzipWriter.Close()
			return err
		}
	}
	if err := tarWriter.Close(); err != nil {
		_ = gzipWriter.Close()
		return err
	}
	return gzipWriter.Close()
}

// archivePath captures a configured path without following directory symlinks.
func (store Store) archivePath(writer *tar.Writer, path string, recursive bool, seen map[string]bool, totalSize *int64) error {
	if path == "/metadata.json" {
		return fmt.Errorf("reserved archive path: %s", path)
	}
	livePath := store.hostPath(path)
	if store.HostPrefix != "" && store.HostPrefix != "/" {
		if err := rejectSymlinkParents(livePath); err != nil {
			return err
		}
	}
	info, err := os.Lstat(livePath)
	if err != nil {
		return err
	}
	if info.IsDir() != recursive && (recursive || !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0) {
		return fmt.Errorf("unexpected file type at %s", path)
	}
	if complete, visited := seen[path]; visited {
		if !complete {
			return fmt.Errorf("cyclic archive symlink: %s", path)
		}
		return nil
	}
	if !info.IsDir() && !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("unsupported file type at %s", path)
	}
	if info.Mode().IsRegular() {
		if info.Size() < 0 || info.Size() > maxArchiveFileSize || *totalSize > maxArchiveTotalSize-info.Size() {
			return fmt.Errorf("source size limit exceeded at %s", path)
		}
		*totalSize += info.Size()
	}
	link := ""
	if info.Mode()&os.ModeSymlink != 0 {
		link, err = os.Readlink(livePath)
		if err != nil {
			return err
		}
	}
	header, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		header.Uid = int(stat.Uid)
		header.Gid = int(stat.Gid)
	}
	header.Name = strings.TrimPrefix(path, "/")
	header.Format = tar.FormatPAX
	if err := writer.WriteHeader(header); err != nil {
		return err
	}
	seen[path] = false
	defer func() { seen[path] = true }()
	if info.Mode().IsRegular() {
		file, err := os.Open(livePath)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(writer, file)
		closeErr := file.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	if info.Mode()&os.ModeSymlink != 0 {
		next := link
		if !filepath.IsAbs(next) {
			next = filepath.Join(filepath.Dir(path), next)
		}
		next = filepath.Clean(next)
		if packageManagedLink(path, next) {
			return nil
		}
		return store.archivePath(writer, next, false, seen, totalSize)
	}
	if recursive {
		entries, err := os.ReadDir(livePath)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			child := filepath.Join(path, entry.Name())
			if postfixRuntimeEndpoint(child, entry.Type()) {
				continue
			}
			if err := store.archivePath(writer, child, entry.IsDir(), seen, totalSize); err != nil {
				return err
			}
		}
	}
	return nil
}

// ArchivePaths lists archive paths without extracting or writing host files.
func ArchivePaths(reader io.Reader) ([]string, error) {
	gzipReader, err := gzip.NewReader(reader)
	if err != nil {
		return nil, err
	}
	defer gzipReader.Close()
	tarReader := tar.NewReader(gzipReader)
	var paths []string
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			if _, err := io.Copy(io.Discard, gzipReader); err != nil {
				return nil, err
			}
			break
		}
		if err != nil {
			return nil, err
		}
		if header.Name == "" || header.Name == "." || header.Name == ".." || filepath.IsAbs(header.Name) || filepath.Clean(header.Name) != header.Name || strings.HasPrefix(header.Name, "../") {
			return nil, fmt.Errorf("unsafe archive path %q", header.Name)
		}
		paths = append(paths, header.Name)
	}
	sort.Strings(paths)
	return paths, nil
}
