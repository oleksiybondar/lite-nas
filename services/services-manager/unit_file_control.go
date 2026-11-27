package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	contract "lite-nas/shared/contracts/servicesmanager"
	"lite-nas/shared/systemd"
)

const unitFileControlSocket = "/run/lite-nas-systemd-unit-file-control.sock"

// socketUnitFileControlRequest carries one validated unit-file operation.
type socketUnitFileControlRequest struct {
	Action  string                    `json:"action"`
	Unit    string                    `json:"unit,omitempty"`
	Targets []contract.WatchdogTarget `json:"targets,omitempty"`
}

// socketUnitFileControlResponse reports the host helper's result.
type socketUnitFileControlResponse struct {
	Completed bool                      `json:"completed"`
	Targets   []contract.WatchdogTarget `json:"targets,omitempty"`
}

// socketUnitFileController sends enable and disable operations to the host's
// narrowly scoped, socket-activated helper.
type socketUnitFileController struct{}

// Control requests exactly one enable or disable operation over the host socket.
func (socketUnitFileController) Control(ctx context.Context, action, unit string) error {
	if (action != "enable" && action != "disable") || !validServiceUnit(unit) {
		return errors.New("invalid unit-file control request")
	}
	_, err := socketUnitFileController{}.request(ctx, socketUnitFileControlRequest{Action: action, Unit: unit})
	return err
}

// WatchdogTargets reads the host-persisted Watchdog policies.
func (socketUnitFileController) WatchdogTargets(ctx context.Context) ([]contract.WatchdogTarget, error) {
	response, err := socketUnitFileController{}.request(ctx, socketUnitFileControlRequest{Action: "watchdog-get"})
	if err != nil {
		return nil, err
	}
	if err := validateWatchdogTargets(response.Targets); err != nil {
		return nil, fmt.Errorf("invalid host Watchdog target response: %w", err)
	}
	return response.Targets, nil
}

// UpdateWatchdogTargets replaces host-persisted Watchdog policies and restarts the monitor.
func (socketUnitFileController) UpdateWatchdogTargets(ctx context.Context, targets []contract.WatchdogTarget) error {
	if err := validateWatchdogTargets(targets); err != nil {
		return fmt.Errorf("invalid Watchdog target update: %w", err)
	}
	_, err := socketUnitFileController{}.request(ctx, socketUnitFileControlRequest{
		Action: "watchdog-update", Targets: targets,
	})
	return err
}

// validateWatchdogTargets checks the host-helper contract at the socket boundary.
func validateWatchdogTargets(targets []contract.WatchdogTarget) error {
	if len(targets) > 32 {
		return errors.New("too many Watchdog targets")
	}
	seen := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if !systemd.ValidUnitName(target.Unit) {
			return errors.New("invalid service unit")
		}
		if target.DesiredState != "running" && target.DesiredState != "stopped" {
			return errors.New("invalid desired runtime state")
		}
		if target.ExpectedEnablement != "" && !systemd.ValidEnablementState(target.ExpectedEnablement) {
			return errors.New("invalid expected enablement")
		}
		if _, exists := seen[target.Unit]; exists {
			return errors.New("duplicate service unit")
		}
		seen[target.Unit] = struct{}{}
	}
	return nil
}

// request sends one typed request over the host's socket-activated helper.
func (socketUnitFileController) request(ctx context.Context, request socketUnitFileControlRequest) (socketUnitFileControlResponse, error) {
	var empty socketUnitFileControlResponse
	connection, err := (&net.Dialer{}).DialContext(ctx, "unix", unitFileControlSocket)
	if err != nil {
		return empty, fmt.Errorf("connect to host unit-file helper: %w", err)
	}
	defer connection.Close()

	deadline := time.Now().Add(28 * time.Second)
	if requestDeadline, ok := ctx.Deadline(); ok && requestDeadline.Before(deadline) {
		deadline = requestDeadline
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return empty, fmt.Errorf("set host unit-file helper deadline: %w", err)
	}
	if err := json.NewEncoder(connection).Encode(request); err != nil {
		return empty, fmt.Errorf("send host unit-file request: %w", err)
	}
	unixConnection, ok := connection.(*net.UnixConn)
	if !ok {
		return empty, errors.New("host unit-file helper connection is not a Unix socket")
	}
	if err := unixConnection.CloseWrite(); err != nil {
		return empty, fmt.Errorf("finish host unit-file request: %w", err)
	}

	decoder := json.NewDecoder(io.LimitReader(connection, 16*1024))
	decoder.DisallowUnknownFields()
	var response socketUnitFileControlResponse
	if err := decoder.Decode(&response); err != nil {
		return empty, fmt.Errorf("read host unit-file response: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return empty, errors.New("host unit-file response contains trailing data")
	}
	if !response.Completed {
		return empty, errors.New("host unit-file operation failed")
	}
	return response, nil
}
