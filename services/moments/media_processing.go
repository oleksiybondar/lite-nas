package main

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	momentscontract "lite-nas/shared/contracts/moments"
	"lite-nas/shared/fileaccess"
	"lite-nas/shared/messaging"
)

// processedSourceMetadata asks the dedicated processor to inspect one granted file.
// Local test and legacy worker instances retain the existing File Service path.
func (m *scanManager) processedSourceMetadata(ctx context.Context, grant, path string) (sourceMetadata, error) {
	if m.places == nil || m.places.messaging == nil {
		return m.files.grantMetadata(ctx, grant, path)
	}
	if len(grant) != 43 || fileaccess.ValidateHostPath(path) != nil {
		return sourceMetadata{}, errors.New("invalid media source")
	}
	var result sourceMetadata
	if err := requestModelService(ctx, m.places.messaging, momentscontract.MediaProcessRPCSubject,
		momentscontract.MediaProcessRequest{Path: path, Grant: grant}, &result, 90*time.Second); err != nil {
		if errors.Is(err, messaging.ErrDecodeFailed) || errors.Is(err, errInvalidAIReply) {
			return sourceMetadata{}, errInvalidAIReply
		}
		if errors.Is(err, errAuxiliaryServiceDisabled) || ctx.Err() != nil {
			return sourceMetadata{}, err
		}
		return sourceMetadata{}, errors.New("Moments media processor request failed")
	}
	if result.Path != path {
		return sourceMetadata{}, errors.New("media processor returned a different source")
	}
	return validateSourceMetadata(result)
}

// uploadedSourceMetadata grants one uploaded path to the processor for this request.
func (m *scanManager) uploadedSourceMetadata(ctx context.Context, token, path string) (sourceMetadata, error) {
	if m.places == nil || m.places.messaging == nil {
		return m.files.metadata(ctx, token, path)
	}
	jobID := uuid.NewString()
	grant, err := m.issueCaptionGrant(ctx, scanJob{ID: jobID}, token, []string{path})
	if err != nil {
		return sourceMetadata{}, err
	}
	defer func() { go m.cleanCaptionGrant(jobID, grant, time.Now().Add(captionJobLifetime)) }()
	return m.processedSourceMetadata(ctx, grant, path)
}
