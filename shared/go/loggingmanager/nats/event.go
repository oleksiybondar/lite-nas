package nats

import (
	"context"
	"strings"
	"time"

	loggingmanagercontract "lite-nas/shared/contracts/loggingmanager"
	sharedloggingmanager "lite-nas/shared/loggingmanager"
	sharedloggingenum "lite-nas/shared/loggingmanager/enum"
	sharedmessaging "lite-nas/shared/messaging"
)

func handleAlert(core *sharedloggingmanager.Core) sharedmessaging.MessageHandler {
	return func(_ context.Context, envelope sharedmessaging.Envelope) error {
		payload, err := decodePayload[loggingmanagercontract.AlertPayload](envelope)
		if err != nil {
			return err
		}
		eventID, err := core.CreateEvent(payload.ToDTO())
		if err != nil {
			return err
		}
		triggerValue := strings.TrimSpace(payload.TriggerValue)
		if triggerValue == "" {
			return nil
		}
		timestamp := strings.TrimSpace(payload.CreatedAt)
		if timestamp == "" {
			timestamp = time.Now().UTC().Format(time.RFC3339)
		}
		return core.AddOccurrence(loggingmanagercontract.AlertOccurrencePayload{
			EventID:   eventID,
			Timestamp: timestamp,
			ValueType: sharedloggingenum.ValueTypeText,
			ValueText: &triggerValue,
		}.ToDTO())
	}
}

func handleAlertOccurrence(core *sharedloggingmanager.Core) sharedmessaging.MessageHandler {
	return func(_ context.Context, envelope sharedmessaging.Envelope) error {
		payload, err := decodePayload[loggingmanagercontract.AlertOccurrencePayload](envelope)
		if err != nil {
			return err
		}
		return core.AddOccurrence(payload.ToDTO())
	}
}
