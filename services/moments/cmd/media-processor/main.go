// Command media-processor extracts source-backed Moments metadata over NATS.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-playground/validator/v10"

	sharedconfig "lite-nas/shared/config"
	momentscontract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/fileaccess"
	"lite-nas/shared/fileio"
	"lite-nas/shared/filetransfer"
	"lite-nas/shared/logger"
	"lite-nas/shared/mediametadata"
	"lite-nas/shared/messaging"
	"lite-nas/shared/modules"
)

const (
	configPath          = "/etc/lite-nas/moments-media-processor.conf"
	mediaReadLimit      = 16 << 20
	mediaProcessTimeout = 90 * time.Second
)

// processorConfig contains the transport and logging settings needed by this service.
type processorConfig struct {
	Messaging sharedconfig.MessagingConfig
	Logging   sharedconfig.LoggingConfig
}

// loadConfig validates the dedicated processor configuration before connecting.
func loadConfig(path string) (processorConfig, error) {
	reader, err := fileio.NewFileReader(path)
	if err != nil {
		return processorConfig{}, err
	}
	file, err := sharedconfig.LoadINI(reader)
	if err != nil {
		return processorConfig{}, err
	}
	messagingConfig, err := sharedconfig.LoadMessagingConfig(file)
	if err != nil {
		return processorConfig{}, err
	}
	loggingConfig, err := sharedconfig.LoadLoggingConfig(file)
	if err != nil {
		return processorConfig{}, err
	}
	return processorConfig{Messaging: messagingConfig, Logging: loggingConfig}, nil
}

// main runs one processor process until its service unit stops it.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, configPath); err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintf(os.Stderr, "moments-media-processor: %v\n", err)
		os.Exit(1)
	}
}

// run owns both NATS connections and drains them after producers stop.
func run(ctx context.Context, path string) error {
	if os.Geteuid() == 0 {
		return errors.New("media processor must run as a non-root user")
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	infra, err := modules.NewCoreClientServerInfra("moments-media-processor", cfg.Logging, cfg.Messaging)
	if err != nil {
		return err
	}
	defer infra.Close()
	if err := registerMediaRPC(infra.Server, infra.Client, infra.Logger); err != nil {
		return err
	}
	<-ctx.Done()
	return ctx.Err()
}

// registerMediaRPC validates every remote source request before file processing.
func registerMediaRPC(server messaging.Server, client messaging.Client, log logger.Logger) error {
	validate := validator.New()
	if err := server.RegisterRPC(momentscontract.MediaProcessRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		if len(envelope.Payload) > 9000 {
			log.Warn("security_audit event=invalid_media_request")
			return nil, errors.New("invalid media request")
		}
		var request momentscontract.MediaProcessRequest
		decoder := json.NewDecoder(bytes.NewReader(envelope.Payload))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			log.Warn("security_audit event=invalid_media_request")
			return nil, errors.New("invalid media request")
		}
		var trailing any
		if decoder.Decode(&trailing) != io.EOF || validate.Struct(request) != nil || fileaccess.ValidateHostPath(request.Path) != nil {
			log.Warn("security_audit event=invalid_media_request")
			return nil, errors.New("invalid media request")
		}
		readCtx, cancel := context.WithTimeout(ctx, mediaProcessTimeout)
		defer cancel()
		return processMedia(readCtx, client, request)
	}); err != nil {
		return err
	}
	return server.RegisterRPC(momentscontract.MediaStatusRPCSubject, func(_ context.Context, envelope messaging.Envelope) (any, error) {
		if string(envelope.Payload) != "{}" {
			return nil, errors.New("invalid media status request")
		}
		return struct {
			Ready bool `json:"ready"`
		}{Ready: true}, nil
	})
}

// processMedia reads only the bytes needed by the established metadata extractor.
func processMedia(ctx context.Context, client messaging.Client, source momentscontract.MediaProcessRequest) (mediametadata.Metadata, error) {
	limit := int64(0)
	if mediametadata.Classify(source.Path) == "IMAGE" {
		limit = mediaReadLimit
	}
	stat, data, err := filetransfer.ReadPrefix(ctx, client, source.Path, source.Grant, limit)
	if err != nil {
		return mediametadata.Metadata{}, err
	}
	return mediametadata.Extract(source.Path, stat.ContentType, data), nil
}
