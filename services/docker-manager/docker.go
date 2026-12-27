package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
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
	fullContainerID  = regexp.MustCompile(`^[a-f0-9]{64}$`)
	fullImageID      = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
	imageReference   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:/@-]*$`)
	containerName    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	environmentEntry = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*=[^\n\r]*$`)
	volumeName       = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
)

// dockerClient uses only the mounted host Docker Unix socket. Socket access can
// control the host daemon, so the container mounts it deliberately under its
// dedicated AppArmor profile and authorization is enforced before operations.
type dockerClient struct{ http *http.Client }

// newDockerClient binds the Engine API transport to that Unix socket; it has no
// TCP dial path or fallback to a remote Docker daemon.
func newDockerClient(path string) dockerClient {
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", path)
	}}
	return dockerClient{http: &http.Client{Transport: transport, Timeout: 3 * time.Minute}}
}

// request selects the daemon's reported API version for one fixed operation.
func (d dockerClient) request(ctx context.Context, method, path string, out any) error {
	versioned, err := d.versionedPath(ctx, path)
	if err != nil {
		return err
	}
	return d.requestPath(ctx, method, versioned, out)
}

// versionedPath validates the daemon version before addressing a fixed API endpoint.
func (d dockerClient) versionedPath(ctx context.Context, path string) (string, error) {
	var version struct {
		APIVersion string `json:"ApiVersion"`
	}
	if err := d.requestPath(ctx, http.MethodGet, "/version", &version); err != nil {
		return "", err
	}
	parts := strings.Split(version.APIVersion, ".")
	if len(parts) != 2 || parts[0] != "1" {
		return "", fmt.Errorf("unsupported Docker API version")
	}
	minor, err := strconv.Atoi(parts[1])
	if err != nil || minor < 40 || minor > 999 {
		return "", fmt.Errorf("unsupported Docker API version")
	}
	return "/v" + version.APIVersion + path, nil
}

// requestPath sends a bounded request to the local Engine API.
func (d dockerClient) requestPath(ctx context.Context, method, path string, out any) error {
	_, err := d.requestPayload(ctx, method, path, nil, out)
	return err
}

// requestPayload sends JSON data and reports the status for expected Docker outcomes.
func (d dockerClient) requestPayload(ctx context.Context, method, path string, payload any, out any) (int, error) {
	var bodyReader io.Reader
	if payload != nil {
		body, err := json.Marshal(payload)
		if err != nil {
			return 0, err
		}
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, bodyReader)
	if err != nil {
		return 0, err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := d.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024+1))
	if err != nil {
		return resp.StatusCode, err
	}
	if len(body) > 4*1024*1024 {
		return resp.StatusCode, fmt.Errorf("Docker response too large")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("Docker returned HTTP %d", resp.StatusCode)
	}
	if out == nil || len(body) == 0 {
		return resp.StatusCode, nil
	}
	return resp.StatusCode, json.Unmarshal(body, out)
}

// containers lists running and stopped containers with usage for active containers.
func (d dockerClient) containers(ctx context.Context) ([]contract.Container, error) {
	items, err := d.containerInventory(ctx)
	if err != nil {
		return nil, err
	}
	collectContainerUsage(ctx, hostCgroupRoot, items)
	return items, ctx.Err()
}

// containerInventory lists Docker metadata without sampling resource usage.
func (d dockerClient) containerInventory(ctx context.Context) ([]contract.Container, error) {
	var rows []struct {
		ID              string            `json:"Id"`
		Names           []string          `json:"Names"`
		Image           string            `json:"Image"`
		ImageID         string            `json:"ImageID"`
		State           string            `json:"State"`
		Status          string            `json:"Status"`
		Labels          map[string]string `json:"Labels"`
		HostConfig      struct{ NetworkMode string }
		NetworkSettings struct {
			Networks map[string]struct {
				NetworkID         string
				IPAddress         string
				GlobalIPv6Address string
			}
		}
	}
	if err := d.request(ctx, http.MethodGet, "/containers/json?all=1", &rows); err != nil {
		return nil, err
	}
	result := make([]contract.Container, 0, len(rows))
	for _, row := range rows {
		attachments := make([]contract.NetworkAttachment, 0, len(row.NetworkSettings.Networks))
		for name, endpoint := range row.NetworkSettings.Networks {
			attachments = append(attachments, contract.NetworkAttachment{
				NetworkID: endpoint.NetworkID, Name: name, IPv4: endpoint.IPAddress, IPv6: endpoint.GlobalIPv6Address,
			})
		}
		sort.Slice(attachments, func(i, j int) bool { return attachments[i].Name < attachments[j].Name })
		result = append(result, contract.Container{
			ID: row.ID, Names: row.Names, Image: row.Image, ImageID: row.ImageID, State: row.State, Status: row.Status,
			IsLiteNAS: row.Labels[liteNASOriginLabel] == "lite-nas", Networks: attachments, NetworkMode: row.HostConfig.NetworkMode,
		})
	}
	return result, nil
}

// images lists all images and marks those referenced by any container.
func (d dockerClient) images(ctx context.Context) ([]contract.Image, error) {
	containers, err := d.containerInventory(ctx)
	if err != nil {
		return nil, err
	}
	byImage := make(map[string][]contract.NetworkAttachment, len(containers))
	for _, container := range containers {
		attachments := byImage[container.ImageID]
		for _, attachment := range container.Networks {
			if !slices.Contains(attachments, attachment) {
				attachments = append(attachments, attachment)
			}
		}
		byImage[container.ImageID] = attachments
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
		attachments, used := byImage[row.ID]
		sort.Slice(attachments, func(i, j int) bool {
			a, b := attachments[i], attachments[j]
			return strings.Join([]string{a.Name, a.IPv4, a.IPv6, a.NetworkID}, " ") <
				strings.Join([]string{b.Name, b.IPv4, b.IPv6, b.NetworkID}, " ")
		})
		result = append(result, contract.Image{
			ID: row.ID, RepoTags: row.RepoTags, Size: row.Size, InUse: used,
			IsLiteNAS: row.Labels[liteNASOriginLabel] == "lite-nas", Networks: attachments,
		})
	}
	return result, nil
}

// networks lists the daemon's networks with their configured IPAM subnets.
func (d dockerClient) networks(ctx context.Context) ([]contract.Network, error) {
	var rows []struct {
		ID       string `json:"Id"`
		Name     string
		Driver   string
		Scope    string
		Internal bool
		Labels   map[string]string
		Options  map[string]string
		IPAM     struct {
			Config []struct{ Subnet, Gateway string }
		}
	}
	if err := d.request(ctx, http.MethodGet, "/networks", &rows); err != nil {
		return nil, err
	}
	result := make([]contract.Network, 0, len(rows))
	for _, row := range rows {
		subnets := make([]string, 0, len(row.IPAM.Config))
		gateways := make([]string, 0, len(row.IPAM.Config))
		for _, pool := range row.IPAM.Config {
			if pool.Subnet != "" {
				subnets = append(subnets, pool.Subnet)
			}
			if pool.Gateway != "" {
				gateways = append(gateways, pool.Gateway)
			}
		}
		var hostInterface string
		switch row.Driver {
		case "bridge":
			hostInterface = row.Options["com.docker.network.bridge.name"]
			if hostInterface == "" && len(row.ID) >= 12 {
				hostInterface = "br-" + row.ID[:12]
			}
		case "macvlan", "ipvlan":
			hostInterface = row.Options["parent"]
		}
		result = append(result, contract.Network{
			ID: row.ID, Name: row.Name, Driver: row.Driver, Scope: row.Scope,
			Subnets: subnets, Gateways: gateways, HostInterface: hostInterface, Internal: row.Internal, IsLiteNAS: row.Labels[liteNASOriginLabel] == "lite-nas",
		})
	}
	return result, nil
}

// action performs one supported operation on a full Docker object ID.
func (d dockerClient) action(ctx context.Context, action, id string) error {
	if action == "prune-containers" {
		return d.request(ctx, http.MethodPost, "/containers/prune?filters="+url.QueryEscape(`{"label":["org.lite-nas.cleanup=disposable"],"label!":["org.lite-nas.moments.model-image"]}`), nil)
	}
	if action == "prune-images" {
		return d.request(ctx, http.MethodPost, "/images/prune?filters="+url.QueryEscape(`{"dangling":["true"],"label":["org.lite-nas.origin=lite-nas"]}`), nil)
	}
	if action == "prune-networks" {
		return d.request(ctx, http.MethodPost, "/networks/prune?filters="+url.QueryEscape(`{"label":["org.lite-nas.cleanup=disposable"],"label!":["org.lite-nas.origin=lite-nas"]}`), nil)
	}
	if action == "delete-image" {
		if !fullImageID.MatchString(id) {
			return fmt.Errorf("invalid image ID")
		}
		containers, err := d.containerInventory(ctx)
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

// create pulls a missing public image, creates one container, then starts it detached.
func (d dockerClient) create(ctx context.Context, input contract.CreateRequest) error {
	if err := validateCreateRequest(input); err != nil {
		return err
	}
	imagePath, err := d.versionedPath(ctx, "/images/"+url.PathEscape(input.Image)+"/json")
	if err != nil {
		return err
	}
	status, err := d.requestPayload(ctx, http.MethodGet, imagePath, nil, nil)
	if err != nil && status != http.StatusNotFound {
		return err
	}
	if status == http.StatusNotFound {
		pullReference := input.Image
		if !strings.Contains(pullReference, "@") && !strings.Contains(filepath.Base(pullReference), ":") {
			pullReference += ":latest"
		}
		pullPath, pathErr := d.versionedPath(ctx, "/images/create?fromImage="+url.QueryEscape(pullReference))
		if pathErr != nil {
			return pathErr
		}
		if err := d.pull(ctx, pullPath); err != nil {
			return err
		}
	}
	ports := make(map[string]map[string]any)
	bindings := make(map[string][]map[string]string)
	for _, port := range input.Ports {
		key := fmt.Sprintf("%d/%s", port.Container, port.Protocol)
		ports[key] = map[string]any{}
		bindings[key] = append(bindings[key], map[string]string{"HostPort": strconv.Itoa(int(port.Host))})
	}
	mounts := make([]map[string]any, 0, len(input.Mounts))
	for _, mount := range input.Mounts {
		kind := "volume"
		if filepath.IsAbs(mount.Source) {
			kind = "bind"
		}
		mounts = append(mounts, map[string]any{"Type": kind, "Source": mount.Source, "Target": mount.Target, "ReadOnly": mount.ReadOnly})
	}
	config := map[string]any{
		"Image": input.Image, "Cmd": input.Command, "Env": input.Environment,
		"Tty": input.Interactive, "OpenStdin": input.Interactive,
		"ExposedPorts": ports,
		"HostConfig":   map[string]any{"PortBindings": bindings, "Mounts": mounts, "RestartPolicy": map[string]string{"Name": input.RestartPolicy}},
	}
	createPath, err := d.versionedPath(ctx, "/containers/create?name="+url.QueryEscape(input.Name))
	if err != nil {
		return err
	}
	var created struct {
		ID string `json:"Id"`
	}
	if _, err := d.requestPayload(ctx, http.MethodPost, createPath, config, &created); err != nil {
		return err
	}
	if !fullContainerID.MatchString(created.ID) {
		return fmt.Errorf("Docker returned invalid container ID")
	}
	return d.request(ctx, http.MethodPost, "/containers/"+created.ID+"/start", nil)
}

// pull reads Docker's progress stream and surfaces registry errors.
func (d dockerClient) pull(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	resp, err := d.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Docker image pull returned HTTP %d", resp.StatusCode)
	}
	limited := &io.LimitedReader{R: resp.Body, N: 16*1024*1024 + 1}
	decoder := json.NewDecoder(limited)
	for {
		var event struct {
			Error string `json:"error"`
		}
		if err := decoder.Decode(&event); err != nil {
			if err == io.EOF {
				if limited.N == 0 {
					return fmt.Errorf("Docker image pull response too large")
				}
				return nil
			}
			return err
		}
		if event.Error != "" {
			return fmt.Errorf("Docker image pull failed: %s", event.Error)
		}
	}
}

// validateCreateRequest checks Docker operands before they reach the Engine API.
func validateCreateRequest(input contract.CreateRequest) error {
	if !imageReference.MatchString(input.Image) || len(input.Image) > 255 || strings.Contains(input.Image, "..") {
		return fmt.Errorf("invalid image reference")
	}
	if input.Name != "" && (!containerName.MatchString(input.Name) || len(input.Name) > 128) {
		return fmt.Errorf("invalid container name")
	}
	if len(input.Command) > 32 || len(input.Environment) > 64 || len(input.Ports) > 32 || len(input.Mounts) > 32 {
		return fmt.Errorf("too many container options")
	}
	for _, value := range input.Environment {
		if !environmentEntry.MatchString(value) {
			return fmt.Errorf("invalid environment variable")
		}
	}
	for _, argument := range input.Command {
		if argument == "" || len(argument) > 1024 {
			return fmt.Errorf("invalid command argument")
		}
	}
	for _, mount := range input.Mounts {
		if len(mount.Source) > 255 || len(mount.Target) > 255 || (!filepath.IsAbs(mount.Source) && !volumeName.MatchString(mount.Source)) || !filepath.IsAbs(mount.Target) || filepath.Clean(mount.Target) != mount.Target || strings.Contains(mount.Source, "..") {
			return fmt.Errorf("invalid mount")
		}
	}
	for _, port := range input.Ports {
		if port.Host == 0 || port.Container == 0 || (port.Protocol != "tcp" && port.Protocol != "udp") {
			return fmt.Errorf("invalid port mapping")
		}
	}
	switch input.RestartPolicy {
	case "no", "always", "unless-stopped", "on-failure":
	default:
		return fmt.Errorf("invalid restart policy")
	}
	return nil
}
