package broker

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

type consumerEnvelopeMeta struct {
	StreamType     string `json:"stream_type"`
	StreamID       string `json:"stream_id"`
	EventType      string `json:"event_type"`
	StreamVersion  int64  `json:"stream_version"`
	GlobalPosition int64  `json:"global_position"`
	EventVersion   int    `json:"event_version"`
}

// NewConsumerPoisonHandler returns a consumer.PoisonHandler that durably records failed
// events into the bounded context's PostgreSQL DLQ table.
func NewConsumerPoisonHandler(pool *pgxpool.Pool, q *dlqpostgres.DLQ, maxRetries int) consumer.PoisonHandler {
	return func(ctx context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
		errorClass := dlq.ErrorClassRetriesExhausted
		attempts := 1 + maxRetries
		if failure.IsPermanent(cause) {
			errorClass = dlq.ErrorClassPermanent
			attempts = 1
		}
		errMsg := ""
		if cause != nil {
			errMsg = cause.Error()
		}

		entries := make([]dlq.NewEntry, len(events))
		for i := range events {
			ev := events[i]
			meta, err := json.Marshal(consumerEnvelopeMeta{
				StreamType:     ev.StreamType,
				StreamID:       ev.StreamID,
				StreamVersion:  ev.StreamVersion,
				EventType:      ev.EventType,
				EventVersion:   ev.EventVersion,
				GlobalPosition: ev.GlobalPosition,
			})
			if err != nil {
				return fmt.Errorf("marshal envelope metadata for event %s: %w", ev.EventID, err)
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
			return fmt.Errorf("record poison batch: %w", err)
		}
		return nil
	}
}
