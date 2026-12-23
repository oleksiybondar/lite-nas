package loggingmanager

import (
	"lite-nas/shared/loggingmanager/dto"
	"lite-nas/shared/loggingmanager/query"
)

// WriteRequest envelopes one queued query with optional deferred write-tail
// intents that the writer applies once per flushed transaction.
//
// Tail intents:
//   - RuntimeStateUpdates are de-duplicated by key; only the latest value per
//     key is persisted at flush tail.
//   - OccurrenceEventID, when present, requests retention for the event
//     receiving an occurrence. Each event is pruned once per transaction.
type WriteRequest struct {
	Query               query.Query
	RuntimeStateUpdates []dto.RuntimeStateRow
	OccurrenceEventID   *string
	// Completion is optional. For lifecycle writes the Core owns a capacity-one
	// channel and reads exactly one result; the Writer is the sole sender and
	// never closes it. The result follows the transaction containing this query.
	Completion chan<- error
}
