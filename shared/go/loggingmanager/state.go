package loggingmanager

import (
	"context"
	"errors"

	"lite-nas/shared/loggingmanager/dto"
	"lite-nas/shared/loggingmanager/enum"
	"lite-nas/shared/loggingmanager/query"
)

// errMFADisabledNormalization marks the immutable outcome of a completed user action.
var errMFADisabledNormalization = errors.New("MFA disabled alerts cannot be normalized")

func (core *Core) setState(ctx context.Context, input dto.SetStateInput) error {
	recID, err := core.loadEventRecID(ctx, input.EventID)
	if err != nil {
		return err
	}

	if input.Status == enum.StatusNormal {
		event, found, err := core.GetEvent(dto.GetEventHistoryInput{EventID: input.EventID})
		if err != nil {
			return err
		}
		if !found || event.Event.RecID != recID {
			return errEventNotFound
		}
		if event.Event.Category == "mfa_disabled" {
			return errMFADisabledNormalization
		}
	}

	message := ""
	if input.Message != nil {
		message = *input.Message
	}

	core.writerInputCh <- WriteRequest{
		Query: query.UpsertEventState(dto.EventStateRow{
			RecID:      recID,
			EventID:    input.EventID,
			EventRecID: recID,
			Status:     input.Status,
			Message:    message,
		}),
	}
	return nil
}
