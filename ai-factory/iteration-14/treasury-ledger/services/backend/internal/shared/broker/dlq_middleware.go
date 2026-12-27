package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/consumer/failure"
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
)

const redrivenFromHeader = "dlq_redriven_from"

// WatermillEnvelopeMeta captures the original topic and headers for faithful DLQ replay.
type WatermillEnvelopeMeta struct {
	Headers map[string]string `json:"headers,omitempty"`
	Topic   string            `json:"topic"`
}

// NewWatermillDLQMiddleware records permanently failing or retry-exhausted messages durably
// in PostgreSQL while never poisoning cancellations or deadline timeouts.
func NewWatermillDLQMiddleware(
	pool *pgxpool.Pool,
	q *dlqpostgres.DLQ,
	queueName, fallbackTopic string,
	maxRetries int,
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
			if failure.IsPermanent(err) || command.IsRejected(err) {
				errorClass = dlq.ErrorClassPermanent
				attempts = 1
			}

			_, recErr := q.Record(orig.Context(), pool, dlq.NewEntry{
				Queue:          queueName,
				Source:         topic,
				OriginalID:     orig.UUID,
				IdempotencyKey: queueName + ":" + orig.UUID,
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

// NewRetryMiddleware builds the standard bounded exponential backoff retry middleware.
func NewRetryMiddleware(maxRetries int) middleware.Retry {
	return middleware.Retry{
		MaxRetries:          maxRetries,
		InitialInterval:     100 * time.Millisecond,
		MaxInterval:         1 * time.Second,
		Multiplier:          2,
		RandomizationFactor: 0.5,
		ShouldRetry: func(p middleware.RetryParams) bool {
			return p.Err != nil &&
				!errors.Is(p.Err, context.Canceled) &&
				!errors.Is(p.Err, context.DeadlineExceeded) &&
				!command.IsRejected(p.Err) &&
				!failure.IsPermanent(p.Err)
		},
	}
}

// NewWatermillRedriver replays a DLQ entry faithfully via a Watermill publisher.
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
