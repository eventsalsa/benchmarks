package dlqhook

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
)

const redrivenFromHeader = "dlq_redriven_from"

// WatermillEnvelopeMeta preserves original destination topic and headers for DLQ replay.
type WatermillEnvelopeMeta struct {
	Headers map[string]string `json:"headers,omitempty"`
	Topic   string            `json:"topic"`
}

// NewWatermillDLQMiddleware returns the outermost durable poison-capture middleware.
// Raw payload bytes are preserved unmodified (never decrypted plaintext).
// Persistence errors propagate so the broker Nacks instead of dropping messages.
func NewWatermillDLQMiddleware(
	pool *pgxpool.Pool,
	q *dlqpostgres.DLQ,
	queueName, fallbackTopic string,
	maxRetries int,
	isPermanent func(error) bool,
) message.HandlerMiddleware {
	return func(next message.HandlerFunc) message.HandlerFunc {
		return func(orig *message.Message) ([]*message.Message, error) {
			msgs, err := next(orig)
			if err == nil {
				return msgs, nil
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}

			topic := message.SubscribeTopicFromCtx(orig.Context())
			if topic == "" {
				topic = fallbackTopic
			}
			headers := make(map[string]string, len(orig.Metadata))
			for k, v := range orig.Metadata {
				headers[k] = v
			}
			meta, marshalErr := json.Marshal(WatermillEnvelopeMeta{
				Topic:   topic,
				Headers: headers,
			})
			if marshalErr != nil {
				return nil, fmt.Errorf("marshal watermill metadata: %w", marshalErr)
			}

			errorClass := dlq.ErrorClassRetriesExhausted
			attempts := 1 + maxRetries
			if isPermanent != nil && isPermanent(err) {
				errorClass = dlq.ErrorClassPermanent
				attempts = 1
			}
			// Omit idempotency key when the broker message carries no UUID so headerless
			// malformed messages are never deduplicated away.
			idemKey := ""
			if orig.UUID != "" {
				idemKey = queueName + ":" + orig.UUID
			}
			_, recErr := q.Record(orig.Context(), pool, dlq.NewEntry{
				Queue:          queueName,
				Source:         topic,
				OriginalID:     orig.UUID,
				IdempotencyKey: idemKey,
				SubjectID:      orig.Metadata.Get("subject_id"),
				ErrorClass:     errorClass,
				ErrorMessage:   err.Error(),
				Attempts:       attempts,
				Payload:        orig.Payload,
				Metadata:       meta,
			})
			if recErr != nil {
				return nil, fmt.Errorf("record to dlq: %w", recErr)
			}
			return nil, nil
		}
	}
}

// NewWatermillRedriver republishes a DLQ entry back to its original topic with headers intact.
func NewWatermillRedriver(pub message.Publisher) dlq.Redriver {
	return dlq.RedriverFunc(func(_ context.Context, entry dlq.Entry) error {
		var meta WatermillEnvelopeMeta
		if err := json.Unmarshal(entry.Metadata, &meta); err != nil {
			return fmt.Errorf("decode watermill metadata: %w", err)
		}
		if meta.Topic == "" {
			return errors.New("watermill metadata missing topic")
		}
		replayed := message.NewMessage(entry.OriginalID, entry.Payload)
		for k, v := range meta.Headers {
			replayed.Metadata.Set(k, v)
		}
		replayed.Metadata.Set(redrivenFromHeader, entry.ID.String())
		return pub.Publish(meta.Topic, replayed)
	})
}
