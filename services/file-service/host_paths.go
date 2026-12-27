package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	"lite-nas/shared/config"
	"lite-nas/shared/fileaccess"
)

// storagePrefix returns the host mount prefix, with native execution as the zero-value default.
func (s *fileService) storagePrefix() string {
	if s.cfg.HostPrefix == "" {
		return string(filepath.Separator)
	}
	return s.cfg.HostPrefix
}

// storagePath maps a validated host-namespace path into the container's filesystem view.
func (s *fileService) storagePath(path string) (string, error) {
	if err := fileaccess.ValidateHostPath(path); err != nil {
		return "", err
	}
	mapped := config.HostPath(s.storagePrefix(), path)
	if err := fileaccess.ValidateHostPath(mapped); err != nil {
		return "", err
	}
	return mapped, nil
}

// hostPath restores the public host spelling for a path returned by the mapped filesystem.
func (s *fileService) hostPath(path string) (string, error) {
	return config.HostPathFrom(s.storagePrefix(), path)
}

// resolveExisting canonicalizes a host path using the container's mapped host mount.
func (s *fileService) resolveExisting(path string) (string, error) {
	mapped, err := s.storagePath(path)
	if err != nil {
		return "", err
	}
	resolved, err := fileaccess.ResolveExisting(mapped)
	if err != nil {
		return "", err
	}
	return s.hostPath(resolved)
}

// resolveNewFile resolves an upload target through the mapped host mount.
func (s *fileService) resolveNewFile(path string) (string, error) {
	mapped, err := s.storagePath(path)
	if err != nil {
		return "", err
	}
	resolved, err := fileaccess.ResolveNewFile(mapped)
	if err != nil {
		return "", err
	}
	return s.hostPath(resolved)
}

// resolveNewDirectory resolves a directory target without following its final entry.
func (s *fileService) resolveNewDirectory(path string) (string, error) {
	mapped, err := s.storagePath(path)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(mapped))
	if err != nil {
		return "", err
	}
	resolved := filepath.Join(parent, filepath.Base(mapped))
	info, err := os.Lstat(resolved)
	if errors.Is(err, os.ErrNotExist) {
		return s.hostPath(resolved)
	}
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fileaccess.ErrInvalidPath
	}
	return s.hostPath(resolved)
}

// invokeMappedWriter keeps upload metadata host-facing while passing the helper a container path.
func (s *fileService) invokeMappedWriter(ctx context.Context, subject fileaccess.Subject, action string, record *uploadRecord, data []byte) (writerResult, error) {
	if record == nil {
		return invokeWriter(ctx, subject, action, nil, data)
	}
	mapped := *record
	target, err := s.storagePath(record.Target)
	if err != nil {
		return writerResult{}, err
	}
	mapped.Target = target
	return invokeWriter(ctx, subject, action, &mapped, data)
}

// runMappedUserCommand maps only filesystem operands before the fixed sudo command runs.
func (s *fileService) runMappedUserCommand(ctx context.Context, subject fileaccess.Subject, binary string, paths ...string) error {
	mapped := append([]string(nil), paths...)
	switch binary {
	case "/bin/mkdir":
		if len(mapped) != 2 {
			return fileaccess.ErrInvalidPath
		}
		path, err := s.storagePath(mapped[1])
		if err != nil {
			return err
		}
		mapped[1] = path
	case "/bin/rm", "/bin/rmdir":
		if len(mapped) != 1 {
			return fileaccess.ErrInvalidPath
		}
		path, err := s.storagePath(mapped[0])
		if err != nil {
			return err
		}
		mapped[0] = path
	default:
		return errors.New("unsupported user command")
	}
	return runUserCommand(ctx, subject, binary, mapped...)
}

// openMappedCat starts the validated reader with a path visible inside the container.
func (s *fileService) openMappedCat(ctx context.Context, subject fileaccess.Subject, path string) (io.ReadCloser, error) {
	mapped, err := s.storagePath(path)
	if err != nil {
		return nil, err
	}
	return openCat(ctx, subject, mapped)
}
