package sharemanagers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"lite-nas/services/share-managers/internal/sharesource"
)

// sourceMount records the daemon-facing path and whether a failed operation must undo its attachment.
type sourceMount struct {
	path, hostPath string
	created        bool
}

// sourceBrokerAvailable identifies installations with dynamic host directory support.
func sourceBrokerAvailable() bool {
	info, err := os.Stat(filepath.Join(sharesource.SocketDirectory, "broker.sock"))
	return err == nil && info.Mode()&os.ModeSocket != 0
}

// prepareShareSource retains legacy configured paths and attaches other host directories on demand.
func prepareShareSource(ctx context.Context, path, hostRoot string, protected []string) (sourceMount, error) {
	if !sharesource.ValidPath(path) {
		return sourceMount{}, errShareDirectory
	}
	mapped, err := allowedShareSource(path, hostRoot, protected)
	if err != nil {
		return sourceMount{}, err
	}
	legacyPath := mapped == "/shares" || strings.HasPrefix(mapped, "/shares/")
	// Preserve existing container paths and their export identity across upgrades.
	if legacyPath && pathOperand.MatchString(mapped) {
		if _, legacyErr := existingDirectory(mapped); legacyErr == nil {
			return sourceMount{path: mapped}, nil
		}
	}
	if !sourceBrokerAvailable() {
		return sourceMount{path: mapped}, nil
	}
	// A legacy alias may point inside a directory the manager cannot traverse.
	// Resolve it to the real host path before asking the broker for that path.
	if hostRoot != "" && legacyPath && (path == "/shares" || strings.HasPrefix(path, "/shares/")) {
		path = hostRoot + strings.TrimPrefix(path, "/shares")
	}
	response, err := callSourceBroker(ctx, sharesource.Request{Path: path})
	if err != nil {
		return sourceMount{}, err
	}
	switch response.Error {
	case sharesource.Invalid:
		return sourceMount{}, errShareDirectory
	case sharesource.Protected:
		return sourceMount{}, errProtectedShareDirectory
	case "":
		return sourceMount{path: filepath.Join(sharesource.ContainerRoot, sharesource.ID(path)), hostPath: path, created: response.Created}, nil
	default:
		return sourceMount{}, errors.New("host share directory could not be attached")
	}
}

// rollback undoes only a mount created by the current failed operation.
func (m sourceMount) rollback(ctx context.Context) error {
	if !m.created {
		return nil
	}
	result, err := callSourceBroker(context.WithoutCancel(ctx), sharesource.Request{Path: m.hostPath, Release: true})
	if err != nil {
		return err
	}
	if result.Error != "" {
		return errors.New("could not undo unused share attachment")
	}
	return nil
}

// roots adds the verified mount alias to the daemon's path validation boundary.
func (m sourceMount) roots(roots []string) []string {
	if m.hostPath == "" {
		return roots
	}
	return []string{m.path}
}

// callSourceBroker exchanges one bounded request over the dedicated local socket.
func callSourceBroker(ctx context.Context, request sharesource.Request) (sharesource.Response, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var response sharesource.Response
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(sharesource.SocketDirectory, "broker.sock"))
	if err != nil {
		return response, fmt.Errorf("connect to share source broker: %w", err)
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return response, err
	}
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return response, err
	}
	err = json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&response)
	return response, err
}

// displayShareSource returns the host directory behind a verified alias.
func displayShareSource(path string) string {
	id, ok := strings.CutPrefix(path, sharesource.ContainerRoot+"/")
	if !ok || len(id) != 64 || strings.Contains(id, "/") {
		return path
	}
	data, err := os.ReadFile(filepath.Join(sharesource.ContainerRoot, ".paths", id))
	if err != nil || sharesource.ID(string(data)) != id {
		return path
	}
	return string(data)
}
