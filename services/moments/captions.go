package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"lite-nas/shared/fileaccess"
	"lite-nas/shared/messaging"
)

const (
	captionModel = "Salesforce/blip-image-captioning-base"
	// Match the Python worker's compressed-image limit before base64 encoding.
	maxCaptionImageBytes = 64 << 20
)

// captionWorker keeps one optional local model loaded for a scan or upload.
type captionWorker struct {
	command       *exec.Cmd
	input         io.WriteCloser
	output        *bufio.Reader
	places        *cityIndex
	failed        bool
	grantRejected bool
	rpc           messaging.Client
}

// captionSource identifies one authorized file for the caption service to fetch.
type captionSource struct {
	Path  string `json:"path"`
	Grant string `json:"grant"`
}

type captionResult struct {
	Caption       string `json:"caption"`
	GrantRejected bool   `json:"grant_rejected"`
}

// startCaptionWorker uses only a provisioned local script and cached model weights.
func startCaptionWorker(ctx context.Context, places *cityIndex) *captionWorker {
	if places == nil {
		return nil
	}
	places.modelMu.Lock()
	defer places.modelMu.Unlock()
	if places.modelContext != nil {
		ctx = places.modelContext
	}
	worker := startCaptionWorkerLocked(ctx, places)
	if worker == nil {
		places.captionError = "worker failed to start or report ready"
	} else {
		places.captionError = ""
	}
	return worker
}

// startCaptionWorkerLocked starts BLIP while the model lifecycle lock is held.
func startCaptionWorkerLocked(ctx context.Context, places *cityIndex) *captionWorker {
	if places == nil || places.captionScript == "" {
		return nil
	}
	if places.captionWorker != nil {
		return places.captionWorker
	}
	if _, err := os.Stat(places.captionScript); err != nil {
		return nil
	}
	command := exec.CommandContext(ctx, "/usr/local/lib/lite-nas/moments/caption-venv/bin/python3", "-u", places.captionScript)
	input, err := command.StdinPipe()
	if err != nil {
		return nil
	}
	output, err := command.StdoutPipe()
	if err != nil {
		_ = input.Close()
		return nil
	}
	// Model import and AppArmor failures belong in the service journal.
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "moments: BLIP worker could not start: %v\n", err)
		_ = input.Close()
		return nil
	}
	worker := &captionWorker{command: command, input: input, output: bufio.NewReader(output), places: places}
	var ready struct {
		Ready bool `json:"ready"`
	}
	line, err := worker.readLine(ctx, 180*time.Second)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "moments: BLIP worker startup failed: %v\n", err)
		worker.close()
		return nil
	}
	if json.Unmarshal(line, &ready) != nil || !ready.Ready {
		_, _ = fmt.Fprintln(os.Stderr, "moments: BLIP worker did not report ready")
		worker.close()
		return nil
	}
	places.captionWorker = worker
	return worker
}

// caption streams one ACL-authorized image to the local model without storing its bytes.
func (worker *captionWorker) caption(ctx context.Context, files fileServiceClient, token, path string) *string {
	return worker.captionWithRequest(ctx, files, token, path, false)
}

// captionWithGrant reads one job-scoped source without a browser credential.
func (worker *captionWorker) captionWithGrant(ctx context.Context, files fileServiceClient, grant, path string) *string {
	return worker.captionWithRequest(ctx, files, grant, path, true)
}

// captionWithRequest streams one authorized image into the local model.
func (worker *captionWorker) captionWithRequest(ctx context.Context, files fileServiceClient, token, path string, grant bool) *string {
	if worker.places.messaging != nil {
		worker.places.captionMu.Lock()
		defer worker.places.captionMu.Unlock()
		var result captionResult
		if !grant || len(token) != 43 || fileaccess.ValidateHostPath(path) != nil {
			return nil
		}
		if err := requestModelService(ctx, worker.places.messaging, "moments.captions.rpc.caption",
			captionSource{Path: path, Grant: token}, &result, 300*time.Second); err != nil {
			return nil
		}
		if result.GrantRejected {
			worker.grantRejected = true
			return nil
		}
		caption := strings.TrimSpace(result.Caption)
		if caption == "" || len(caption) > 512 {
			return nil
		}
		return &caption
	}
	var response *http.Response
	var err error
	for {
		if grant {
			response, err = files.captionRequest(ctx, token, path)
		} else {
			response, err = files.request(ctx, token, "", path, "")
		}
		if !grant || (err == nil && response.StatusCode < http.StatusInternalServerError) {
			break
		}
		if response != nil {
			_ = response.Body.Close()
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(10 * time.Second):
		}
	}
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if grant && response.StatusCode == http.StatusUnauthorized {
		worker.grantRejected = true
		return nil
	}
	if response.StatusCode != http.StatusOK || response.ContentLength > maxCaptionImageBytes {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxCaptionImageBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxCaptionImageBytes {
		return nil
	}
	request, err := json.Marshal(struct {
		Image string `json:"image"`
	}{Image: base64.StdEncoding.EncodeToString(data)})
	if err != nil {
		return nil
	}
	worker.places.captionMu.Lock()
	defer worker.places.captionMu.Unlock()
	worker.places.modelMu.Lock()
	current := worker.places.captionWorker
	worker.places.modelMu.Unlock()
	if current == nil {
		return nil
	}
	worker = current
	if worker.failed {
		return nil
	}
	if _, err := io.Copy(worker.input, bytes.NewReader(append(request, '\n'))); err != nil {
		worker.failed = true
		return nil
	}
	line, err := worker.readLine(ctx, 180*time.Second)
	if err != nil || len(line) > 4096 {
		if err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "moments: BLIP image caption failed: %v\n", err)
		} else {
			_, _ = fmt.Fprintln(os.Stderr, "moments: BLIP image caption response exceeded limit")
		}
		worker.failed = true
		return nil
	}
	var result struct {
		Caption string `json:"caption"`
	}
	if json.Unmarshal(line, &result) != nil {
		worker.failed = true
		return nil
	}
	caption := strings.TrimSpace(result.Caption)
	if caption == "" || len(caption) > 512 {
		return nil
	}
	return &caption
}

// requestModelService retries idempotent inference while a crashed model service restarts.
// Other RPC failures return to the caller, and the original operation deadline still applies.
func requestModelService(ctx context.Context, client messaging.Client, subject string, request, response any, timeout time.Duration) error {
	deadlineCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	statusSubject := ""
	if strings.HasPrefix(subject, "moments.captions.rpc.caption") {
		statusSubject = "moments.captions.rpc.status"
	} else if strings.HasPrefix(subject, "moments.vectors.rpc.embed") {
		statusSubject = "moments.vectors.rpc.status"
	} else if subject == "moments.translate.rpc.detect" || subject == "moments.translate.rpc.translate" {
		statusSubject = "moments.translate.rpc.status"
	}
	for {
		err := client.Request(deadlineCtx, subject, request, response)
		if err == nil || statusSubject == "" || deadlineCtx.Err() != nil {
			return err
		}
		var status struct {
			Ready bool `json:"ready"`
		}
		probeCtx, stop := context.WithTimeout(deadlineCtx, 5*time.Second)
		probeErr := client.Request(probeCtx, statusSubject, struct{}{}, &status)
		stop()
		if probeErr == nil && status.Ready {
			return err
		}
		select {
		case <-deadlineCtx.Done():
			return deadlineCtx.Err()
		case <-time.After(10 * time.Second):
		}
	}
}

// readLine bounds one local worker reply; its single producer sends to a one-slot
// result channel, which needs no close because the read ends after one reply.
func (worker *captionWorker) readLine(ctx context.Context, timeout time.Duration) ([]byte, error) {
	type result struct {
		line []byte
		err  error
	}
	replies := make(chan result, 1)
	go func() {
		line, err := worker.output.ReadSlice('\n')
		select {
		case replies <- result{line: line, err: err}:
		case <-ctx.Done():
		}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case reply := <-replies:
		if reply.err != nil {
			worker.failed = true
			_ = worker.command.Process.Kill()
		}
		return reply.line, reply.err
	case <-timer.C:
		worker.failed = true
		_ = worker.command.Process.Kill()
		return nil, errors.New("caption worker timed out")
	case <-ctx.Done():
		worker.failed = true
		_ = worker.command.Process.Kill()
		return nil, ctx.Err()
	}
}

// close stops the local process and releases the single-model capacity.
func (worker *captionWorker) close() {
	_ = worker.input.Close()
	_ = worker.command.Wait()
}
