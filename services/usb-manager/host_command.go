package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"strings"
	"time"
)

const (
	usbguardSocket    = "/run/lite-nas-usb-manager/command.sock"
	usbguardTimeout   = 20 * time.Second
	maxUSBGuardOutput = 1024 * 1024
	maxUSBGuardError  = 4096
)

type usbguardRequest struct {
	Action    string `json:"action"`
	DeviceID  string `json:"device_id,omitempty"`
	Permanent bool   `json:"permanent,omitempty"`
}

type usbguardResponse struct {
	Output []byte `json:"output,omitempty"`
	Error  string `json:"error,omitempty"`
}

type usbguardSocketRunner struct{}

// Run sends a fixed command to the host helper and reads its bounded response.
func (usbguardSocketRunner) Run(ctx context.Context, request usbguardRequest) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, usbguardTimeout+time.Second)
	defer cancel()
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "unix", usbguardSocket)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return nil, err
	}
	var response usbguardResponse
	if err := json.NewDecoder(io.LimitReader(conn, 2*maxUSBGuardOutput)).Decode(&response); err != nil {
		return nil, err
	}
	if response.Error != "" {
		return nil, errors.New(response.Error)
	}
	return response.Output, nil
}

// serveUSBGuardCommand handles a single connection accepted by systemd.
func serveUSBGuardCommand(input io.Reader, output io.Writer) error {
	var request usbguardRequest
	decoder := json.NewDecoder(io.LimitReader(input, 1024))
	decoder.DisallowUnknownFields()
	response := usbguardResponse{}
	if err := decoder.Decode(&request); err != nil {
		response.Error = "invalid USBGuard request"
	} else {
		ctx, cancel := context.WithTimeout(context.Background(), usbguardTimeout)
		defer cancel()
		result, err := runUSBGuardCommand(ctx, request)
		if err != nil {
			response.Error = err.Error()
		} else {
			response.Output = result
		}
	}
	return json.NewEncoder(output).Encode(response)
}

// usbguardArguments enforces the host allowlist independently of RPC validation.
func usbguardArguments(request usbguardRequest) ([]string, error) {
	switch request.Action {
	case "list-devices":
		if request.DeviceID != "" || request.Permanent {
			return nil, errors.New("list-devices takes no device decision")
		}
		return []string{request.Action}, nil
	case "allow-device", "block-device":
		if !deviceIDPattern.MatchString(request.DeviceID) {
			return nil, errors.New("invalid USBGuard device ID")
		}
		args := []string{request.Action}
		if request.Permanent {
			args = append(args, "--permanent")
		}
		return append(args, request.DeviceID), nil
	default:
		return nil, errors.New("unsupported USBGuard action")
	}
}

// runUSBGuardCommand invokes the fixed host executable without a shell.
func runUSBGuardCommand(ctx context.Context, request usbguardRequest) ([]byte, error) {
	args, err := usbguardArguments(request)
	if err != nil {
		return nil, err
	}
	output, err := exec.CommandContext(ctx, "/usr/bin/usbguard", args...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			detail := strings.TrimSpace(string(exitErr.Stderr))
			if detail != "" {
				return nil, fmt.Errorf("usbguard %s failed: %w: %s", request.Action, err, detail[:min(len(detail), maxUSBGuardError)])
			}
		}
		return nil, fmt.Errorf("usbguard %s failed: %w", request.Action, err)
	}
	if len(output) > maxUSBGuardOutput {
		return nil, errors.New("usbguard output too large")
	}
	return output, nil
}
