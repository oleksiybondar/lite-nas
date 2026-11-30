package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/go-playground/validator/v10"

	filescontract "lite-nas/shared/contracts/files"
	"lite-nas/shared/fileaccess"
	"lite-nas/shared/filetransfer"
	"lite-nas/shared/messaging"
)

// registerSourceReadRPC exposes only exact grant-scoped file reads to processors.
func (s *fileService) registerSourceReadRPC(server messaging.Server) error {
	validate := validator.New()
	return server.RegisterRPC(filescontract.SourceReadRPCSubject, func(ctx context.Context, envelope messaging.Envelope) (any, error) {
		if len(envelope.Payload) > 9000 {
			return nil, errors.New("invalid source read request")
		}
		var request filescontract.SourceReadRequest
		decoder := json.NewDecoder(bytes.NewReader(envelope.Payload))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil {
			return nil, errors.New("invalid source read request")
		}
		var trailing any
		if decoder.Decode(&trailing) != io.EOF {
			return nil, errors.New("invalid source read request")
		}
		if err := validate.Struct(request); err != nil || request.Offset > filescontract.SourceMaxOffset || validateCaptionPath(request.Path) != nil {
			return nil, errors.New("invalid source read request")
		}
		if request.MetadataOnly && request.Offset != 0 {
			return nil, errors.New("invalid source read request")
		}
		return s.readSourceChunk(ctx, request)
	})
}

// readSourceChunk applies the same path, grant, policy, and user read checks as HTTP.
func (s *fileService) readSourceChunk(ctx context.Context, request filescontract.SourceReadRequest) (filescontract.SourceReadResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	resolved, err := s.resolveExisting(request.Path)
	if err != nil {
		return filescontract.SourceReadResponse{}, errors.New("caption source unavailable")
	}
	subject, err := s.auth.ResolveCaptionGrant(ctx, request.Grant, resolved)
	if err != nil {
		if errors.Is(err, fileaccess.ErrUnauthenticated) {
			return filescontract.SourceReadResponse{}, errors.New("caption grant rejected")
		}
		return filescontract.SourceReadResponse{}, errors.New("caption authorization unavailable")
	}
	scope, err := s.policy.ReadScope(subject.Groups)
	if err != nil {
		return filescontract.SourceReadResponse{}, errors.New("caption authorization unavailable")
	}
	if !scope.AllowsFile(resolved) {
		return filescontract.SourceReadResponse{}, errors.New("caption source forbidden")
	}
	if err := s.authorizeRead(ctx, subject, resolved); err != nil {
		if errors.Is(err, fileaccess.ErrDenied) {
			return filescontract.SourceReadResponse{}, errors.New("caption source forbidden")
		}
		return filescontract.SourceReadResponse{}, errors.New("caption authorization unavailable")
	}
	storagePath, err := s.storagePath(resolved)
	if err != nil {
		return filescontract.SourceReadResponse{}, errors.New("caption source unavailable")
	}
	info, err := os.Stat(storagePath)
	if err != nil || !info.Mode().IsRegular() || (!request.MetadataOnly && request.Offset >= info.Size()) {
		return filescontract.SourceReadResponse{}, errors.New("caption source unavailable")
	}
	device, inode := fileIdentity(info)
	result := filescontract.SourceReadResponse{
		Size: info.Size(), Identity: fmt.Sprintf("%x-%x-%x-%x", device, inode, info.Size(), info.ModTime().UnixNano()),
		ContentType: s.safeContentType(resolved, false),
	}
	if request.MetadataOnly {
		return result, nil
	}
	length, err := filetransfer.ChunkLength(info.Size(), request.Offset)
	if err != nil {
		return filescontract.SourceReadResponse{}, errors.New("caption source unavailable")
	}
	stream, err := s.readerCommand(ctx, subject, resolved)
	if err != nil {
		return filescontract.SourceReadResponse{}, errors.New("caption source unavailable")
	}
	defer stream.Close()
	if _, err := io.CopyN(io.Discard, stream, request.Offset); err != nil {
		return filescontract.SourceReadResponse{}, errors.New("caption source unavailable")
	}
	data := make([]byte, length)
	if _, err := io.ReadFull(stream, data); err != nil {
		return filescontract.SourceReadResponse{}, errors.New("caption source unavailable")
	}
	after, err := os.Stat(storagePath)
	if err != nil || !after.Mode().IsRegular() || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return filescontract.SourceReadResponse{}, errors.New("caption source changed during read")
	}
	afterDevice, afterInode := fileIdentity(after)
	if afterDevice != device || afterInode != inode {
		return filescontract.SourceReadResponse{}, errors.New("caption source changed during read")
	}
	result.Data = data
	return result, nil
}
