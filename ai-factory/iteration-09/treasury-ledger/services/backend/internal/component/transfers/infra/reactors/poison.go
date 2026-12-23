package reactors

import (
	"context"
	"encoding/json"
	"time"

	"eventsalsa.dev/consumer"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPoisonHandler records exhausted or permanent event-consumer failures with envelope metadata
// and without storing payloads or decrypted banking details. When eventTypes are supplied,
// events outside those types (filtered-out events in the same read window) are not recorded.
func NewPoisonHandler(pool *pgxpool.Pool, eventTypes ...string) consumer.PoisonHandler {
	accepted := make(map[string]struct{}, len(eventTypes))
	for _, eventType := range eventTypes {
		accepted[eventType] = struct{}{}
	}
	return func(ctx context.Context, handlerName string, events []store.PersistedEvent, cause error) error {
		for _, event := range events {
			if len(accepted) > 0 {
				if _, ok := accepted[event.EventType]; !ok {
					continue
				}
			}
			_, err := pool.Exec(ctx, `
				INSERT INTO transfers.consumer_poison (
					handler_name, stream_type, stream_id, event_type, event_id, event_version,
					error_message, global_position, stream_version, trace_id, causation_id,
					metadata, event_created_at
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::jsonb,$13)
			`,
				handlerName,
				event.StreamType,
				event.StreamID,
				event.EventType,
				event.EventID.String(),
				event.EventVersion,
				truncateError(cause),
				event.GlobalPosition,
				event.StreamVersion,
				nullableString(event.TraceID),
				nullableString(event.CausationID),
				metadataJSON(event.Metadata),
				nullableTime(event.CreatedAt),
			)
			if err != nil {
				return err
			}
		}
		return nil
	}
}

func nullableString(value store.NullString) any {
	if !value.Valid {
		return nil
	}
	return value.String
}

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value
}

func metadataJSON(metadata []byte) any {
	if len(metadata) == 0 || !json.Valid(metadata) {
		return nil
	}
	return string(metadata)
}

func truncateError(err error) string {
	if err == nil {
		return ""
	}
	message := err.Error()
	if len(message) > 2000 {
		return message[:2000]
	}
	return message
}
