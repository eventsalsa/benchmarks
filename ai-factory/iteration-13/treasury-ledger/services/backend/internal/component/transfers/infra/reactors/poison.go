// Package reactors implements event-store reactors and relays for transfers.
package reactors

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
	"eventsalsa.dev/store"
)

// EventEnvelopeMeta captures persisted event metadata for DLQ replay/inspection.
type EventEnvelopeMeta struct {
	StreamType     string `json:"stream_type"`
	StreamID       string `json:"stream_id"`
	EventType      string `json:"event_type"`
	StreamVersion  int64  `json:"stream_version"`
	GlobalPosition int64  `json:"global_position"`
	EventVersion   int    `json:"event_version"`
}

// NewConsumerPoisonHandler records poisoned events durably into transfers.dlq_entries.
func NewConsumerPoisonHandler(pool *pgxpool.Pool, q *dlqpostgres.DLQ, maxRetries int) consumer.PoisonHandler {
	return func(ctx context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
		errorClass := "RetriesExhausted"
		attempts := 1 + maxRetries
		if failure.IsPermanent(cause) {
			errorClass = "PermanentFailure"
			attempts = 1
		}
		errMsg := ""
		if cause != nil {
			errMsg = cause.Error()
		}
		entries := make([]dlq.NewEntry, len(events))
		for i := range events {
			ev := events[i]
			meta, err := json.Marshal(EventEnvelopeMeta{
				StreamType:     ev.StreamType,
				StreamID:       ev.StreamID,
				EventType:      ev.EventType,
				StreamVersion:  ev.StreamVersion,
				GlobalPosition: ev.GlobalPosition,
				EventVersion:   ev.EventVersion,
			})
			if err != nil {
				return fmt.Errorf("marshal poison metadata for %s: %w", ev.EventID, err)
			}
			entries[i] = dlq.NewEntry{
				Queue:          handlerName,
				Source:         ev.StreamType + "/" + ev.EventType,
				OriginalID:     ev.EventID.String(),
				IdempotencyKey: fmt.Sprintf("%s:%d", handlerName, ev.GlobalPosition),
				SubjectID:      ev.StreamID,
				ErrorClass:     errorClass,
				ErrorMessage:   errMsg,
				Attempts:       attempts,
				Payload:        ev.Payload,
				Metadata:       meta,
			}
		}
		if _, err := q.RecordBatch(ctx, pool, entries); err != nil {
			return fmt.Errorf("record poison batch to transfers.dlq_entries: %w", err)
		}
		return nil
	}
}
