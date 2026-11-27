package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"
)

const unitFileControlSocket = "/run/lite-nas-systemd-unit-file-control.sock"

// socketUnitFileControlRequest carries one validated unit-file operation.
type socketUnitFileControlRequest struct {
	Action string `json:"action"`
	Unit   string `json:"unit"`
}

// socketUnitFileControlResponse reports the host helper's result.
type socketUnitFileControlResponse struct {
	Completed bool `json:"completed"`
}

// socketUnitFileController sends enable and disable operations to the host's
// narrowly scoped, socket-activated helper.
type socketUnitFileController struct{}

// Control requests exactly one enable or disable operation over the host socket.
func (socketUnitFileController) Control(ctx context.Context, action, unit string) error {
	if (action != "enable" && action != "disable") || !validServiceUnit(unit) {
		return errors.New("invalid unit-file control request")
	}
	connection, err := (&net.Dialer{}).DialContext(ctx, "unix", unitFileControlSocket)
	if err != nil {
		return fmt.Errorf("connect to host unit-file helper: %w", err)
	}
	defer connection.Close()

	deadline := time.Now().Add(20 * time.Second)
	if requestDeadline, ok := ctx.Deadline(); ok && requestDeadline.Before(deadline) {
		deadline = requestDeadline
	}
	if err := connection.SetDeadline(deadline); err != nil {
		return fmt.Errorf("set host unit-file helper deadline: %w", err)
	}
	if err := json.NewEncoder(connection).Encode(socketUnitFileControlRequest{Action: action, Unit: unit}); err != nil {
		return fmt.Errorf("send host unit-file request: %w", err)
	}
	unixConnection, ok := connection.(*net.UnixConn)
	if !ok {
		return errors.New("host unit-file helper connection is not a Unix socket")
	}
	if err := unixConnection.CloseWrite(); err != nil {
		return fmt.Errorf("finish host unit-file request: %w", err)
	}

	decoder := json.NewDecoder(io.LimitReader(connection, 1024))
	decoder.DisallowUnknownFields()
	var response socketUnitFileControlResponse
	if err := decoder.Decode(&response); err != nil {
		return fmt.Errorf("read host unit-file response: %w", err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("host unit-file response contains trailing data")
	}
	if !response.Completed {
		return errors.New("host unit-file operation failed")
	}
	return nil
}
