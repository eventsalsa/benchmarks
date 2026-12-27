package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"uuid"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
)

const redrivenFromHeader = "dlq_redriven_from"

// WatermillEnvelopeMeta persists routing metadata needed for faithful DLQ replay.
type WatermillEnvelopeMeta struct {
	Headers map[string]string `json:"headers,omitempty"`
	Topic   string            `json:"topic"`
}

// NewWatermillDLQMiddleware mounts outermost on Watermill subscriber handlers to persist raw poison payloads.
// Preserves original incoming ciphertext bytes on downstream failure.
func NewWatermillDLQMiddleware(
	pool *pgxpool.Pool,
	q *dlqpostgres.DLQ,
	queueName, fallbackTopic string,
	maxRetries int,
	isPermanent func(error) bool,
) message.HandlerMiddleware {
	return func(next message.HandlerFunc) message.HandlerFunc {
		return func(orig *message.Message) ([]*message.Message, error) {
			// Pass a clone downstream so handlers cannot mutate raw payload/headers before DLQ capture.
			candidate := orig.Copy()
			candidate.SetContext(orig.Context())
			msgs, err := next(candidate)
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

			errorClass := "RetriesExhausted"
			attempts := 1 + maxRetries
			if isPermanent != nil && isPermanent(err) {
				errorClass = "PermanentFailure"
				attempts = 1
			}
			origID := strings.TrimSpace(orig.UUID)
			idemKey := queueName + ":" + origID
			if origID == "" {
				idemKey = queueName + ":anon:" + uuid.New().String()
			}
			_, recErr := q.Record(orig.Context(), pool, dlq.NewEntry{
				Queue:          queueName,
				Source:         topic,
				OriginalID:     origID,
				IdempotencyKey: idemKey,
				SubjectID:      orig.Metadata.Get("subject_id"),
				ErrorClass:     errorClass,
				ErrorMessage:   err.Error(),
				Attempts:       attempts,
				Payload:        orig.Payload,
				Metadata:       meta,
			})
			if recErr != nil {
				return nil, fmt.Errorf("record to consultations dlq: %w", recErr)
			}
			return nil, nil
		}
	}
}

// NewWatermillRedriver returns a dlq.Redriver that republishes raw payloads and headers to NATS JetStream.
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
