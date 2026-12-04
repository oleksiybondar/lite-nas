package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	contract "lite-nas/shared/contracts/networkmanager"
)

// hostResponse returns a bounded result or a fixed public error to the RPC process.
type hostResponse struct {
	Outputs []string `json:"outputs,omitempty"`
	Error   string   `json:"error,omitempty"`
}

// serveHost validates the local request again before using host privileges.
func serveHost(ctx context.Context, service string, input io.Reader, output io.Writer) error {
	var operation contract.Operation
	if err := decode(input, maxRequest, &operation); err != nil {
		return errors.New("invalid host request")
	}
	outputs, err := execute(ctx, service, operation)
	response := hostResponse{Outputs: outputs}
	if err != nil {
		response.Error = "host command failed"
	}
	return errors.Join(json.NewEncoder(output).Encode(response), err)
}

// callHost sends only operation data over the dedicated systemd Unix socket.
func callHost(ctx context.Context, service string, operation contract.Operation) (contract.Response, error) {
	connection, err := (&net.Dialer{}).DialContext(ctx, "unix", "/run/lite-nas/"+service+"/command.sock")
	if err != nil {
		return contract.Response{}, err
	}
	defer connection.Close()
	unix := connection.(*net.UnixConn)
	stop := context.AfterFunc(ctx, func() { _ = unix.Close() })
	defer stop()
	if err := json.NewEncoder(unix).Encode(operation); err != nil {
		return contract.Response{}, err
	}
	if err := unix.CloseWrite(); err != nil {
		return contract.Response{}, err
	}
	var response hostResponse
	if err := decode(unix, 6*maxOutput+1024, &response); err != nil {
		return contract.Response{}, err
	}
	if response.Error != "" {
		return contract.Response{}, errors.New(response.Error)
	}
	if operation.Kind == "list" {
		return inventory(service, response.Outputs)
	}
	result := contract.Response{Completed: true}
	if len(response.Outputs) == 1 {
		result.Output = response.Outputs[0]
	}
	return result, nil
}

// commandOutput caps the amount of CLI output retained in memory.
type commandOutput struct {
	buffer    bytes.Buffer
	remaining int
}

// Write satisfies io.Writer and fails as soon as the shared output limit is reached.
func (output *commandOutput) Write(data []byte) (int, error) {
	if len(data) > output.remaining-output.buffer.Len() {
		return 0, errors.New("command output exceeds limit")
	}
	return output.buffer.Write(data)
}

// execute runs fixed host binaries with no shell and one timeout for the operation.
func execute(ctx context.Context, service string, operation contract.Operation) ([]string, error) {
	args, err := commands(service, operation)
	if err != nil {
		return nil, err
	}
	executable := "/usr/sbin/ip"
	if service == contract.FirewallService {
		executable = "/usr/sbin/ufw"
	}
	ctx, cancel := context.WithTimeout(ctx, commandTimeout)
	defer cancel()
	environment := hostCommandEnvironment(service)
	run := func(arguments ...string) (string, error) {
		return runHostCommand(ctx, executable, environment, arguments, maxOutput)
	}
	if service == contract.FirewallService && operation.Kind != "list" {
		outcome, err := mutateFirewall(operation, args[0], run)
		if err != nil {
			return nil, err
		}
		return []string{outcome}, nil
	}
	var outputs []string
	remaining := maxOutput
	for _, argv := range args {
		output, err := runHostCommand(ctx, executable, environment, argv, remaining)
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", service, operation.Kind, err)
		}
		if operation.Kind == "list" {
			outputs = append(outputs, output)
			remaining -= len(output)
		}
	}
	return outputs, nil
}

// hostCommandEnvironment fixes command paths and locale while preserving the
// AppArmor-approved per-invocation temporary directory set by systemd for UFW.
func hostCommandEnvironment(service string) []string {
	env := []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	if service == contract.FirewallService {
		if directory := os.Getenv("TMPDIR"); directory != "" {
			env = append(env, "TMPDIR="+directory)
		}
	}
	return env
}

// runHostCommand captures bounded output from one fixed host CLI invocation.
func runHostCommand(ctx context.Context, executable string, environment, arguments []string, limit int) (string, error) {
	output := commandOutput{remaining: limit}
	command := exec.CommandContext(ctx, executable, arguments...)
	command.Env = environment
	command.Stdout = &output
	command.Stderr = &output
	command.WaitDelay = time.Second
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("%s exited: %w", executable, err)
	}
	return strings.TrimSpace(output.buffer.String()), nil
}
