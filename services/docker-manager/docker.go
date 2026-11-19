package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	contract "lite-nas/shared/contracts/dockermanager"
)

const (
	socketPath         = "/var/run/docker.sock"
	liteNASOriginLabel = "org.lite-nas.origin"
)

var (
	fullContainerID = regexp.MustCompile(`^[a-f0-9]{64}$`)
	fullImageID     = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
)

// dockerClient restricts communication to the mounted Docker Unix socket.
type dockerClient struct{ http *http.Client }

// newDockerClient constructs an HTTP client with no TCP dial path.
func newDockerClient(path string) dockerClient {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	return dockerClient{http: &http.Client{Transport: transport, Timeout: 20 * time.Second}}
}

// request selects the daemon's reported API version for one fixed operation.
func (d dockerClient) request(ctx context.Context, method, path string, out any) error {
	var version struct {
		APIVersion string `json:"ApiVersion"`
	}
	if err := d.requestPath(ctx, http.MethodGet, "/version", &version); err != nil {
		return err
	}
	parts := strings.Split(version.APIVersion, ".")
	if len(parts) != 2 || parts[0] != "1" {
		return fmt.Errorf("unsupported Docker API version")
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil || minor < 40 || minor > 999 {
		return fmt.Errorf("unsupported Docker API version")
	}
	return d.requestPath(ctx, method, "/v"+version.APIVersion+path, out)
}

// requestPath sends a bounded request to the local Engine API.
func (d dockerClient) requestPath(ctx context.Context, method, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	resp, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024+1))
	if err != nil {
		return err
	}
	if len(body) > 4*1024*1024 {
		return fmt.Errorf("Docker response too large")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Docker returned HTTP %d", resp.StatusCode)
	}
	if out == nil || len(body) == 0 {
		return nil
	}
	return json.Unmarshal(body, out)
}

// containers lists both running and stopped containers.
func (d dockerClient) containers(ctx context.Context) ([]contract.Container, error) {
	var rows []struct {
		ID      string            `json:"Id"`
		Names   []string          `json:"Names"`
		Image   string            `json:"Image"`
		ImageID string            `json:"ImageID"`
		State   string            `json:"State"`
		Status  string            `json:"Status"`
		Labels  map[string]string `json:"Labels"`
	}
	if err := d.request(ctx, http.MethodGet, "/containers/json?all=1", &rows); err != nil {
		return nil, err
	}
	result := make([]contract.Container, 0, len(rows))
	for _, row := range rows {
		result = append(result, contract.Container{ID: row.ID, Names: row.Names, Image: row.Image, ImageID: row.ImageID, State: row.State, Status: row.Status, IsLiteNAS: row.Labels[liteNASOriginLabel] == "lite-nas"})
	}
	return result, nil
}

// images lists all images and marks those referenced by any container.
func (d dockerClient) images(ctx context.Context) ([]contract.Image, error) {
	containers, err := d.containers(ctx)
	if err != nil {
		return nil, err
	}
	used := make(map[string]bool, len(containers))
	for _, container := range containers {
		used[container.ImageID] = true
	}
	var rows []struct {
		ID       string            `json:"Id"`
		RepoTags []string          `json:"RepoTags"`
		Size     int64             `json:"Size"`
		Labels   map[string]string `json:"Labels"`
	}
	if err := d.request(ctx, http.MethodGet, "/images/json?all=1", &rows); err != nil {
		return nil, err
	}
	result := make([]contract.Image, 0, len(rows))
	for _, row := range rows {
		result = append(result, contract.Image{ID: row.ID, RepoTags: row.RepoTags, Size: row.Size, InUse: used[row.ID], IsLiteNAS: row.Labels[liteNASOriginLabel] == "lite-nas"})
	}
	return result, nil
}

// action performs one supported operation on a full Docker object ID.
func (d dockerClient) action(ctx context.Context, action, id string) error {
	if action == "delete-image" {
		if !fullImageID.MatchString(id) {
			return fmt.Errorf("invalid image ID")
		}
		containers, err := d.containers(ctx)
		if err != nil {
			return err
		}
		for _, container := range containers {
			if container.ImageID == id {
				return fmt.Errorf("image is used by a container")
			}
		}
		return d.request(ctx, http.MethodDelete, "/images/"+id+"?force=0&noprune=1", nil)
	}
	if !fullContainerID.MatchString(id) {
		return fmt.Errorf("invalid container ID")
	}
	switch action {
	case "start":
		return d.request(ctx, http.MethodPost, "/containers/"+id+"/start", nil)
	case "stop":
		return d.request(ctx, http.MethodPost, "/containers/"+id+"/stop?t=10", nil)
	case "remove":
		return d.request(ctx, http.MethodDelete, "/containers/"+id+"?force=0&v=0", nil)
	default:
		return fmt.Errorf("unsupported Docker action: %s", strings.TrimSpace(action))
	}
}
