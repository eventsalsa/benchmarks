package messaging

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

// EnvelopeMeta captures the original topic and headers for faithful DLQ replay.
type EnvelopeMeta struct {
	Headers map[string]string `json:"headers,omitempty"`
	Topic   string            `json:"topic"`
}

// NewDLQ constructs the schema-qualified ledger DLQ client.
func NewDLQ(opts ...dlqpostgres.Option) (*dlqpostgres.DLQ, error) {
	base := []dlqpostgres.Option{
		dlqpostgres.WithEntriesTable("ledger.dlq_entries"),
		dlqpostgres.WithArchiveTable("ledger.dlq_archive"),
	}
	return dlqpostgres.New(append(base, opts...)...)
}

// NewWatermillDLQMiddleware persists raw unrecoverable message bytes into ledger.dlq_entries.
// Must be mounted outermost on each subscriber handler.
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
			meta, marshalErr := json.Marshal(EnvelopeMeta{
				Topic:   topic,
				Headers: headers,
			})
			if marshalErr != nil {
				return nil, fmt.Errorf("marshal envelope metadata: %w", marshalErr)
			}

			errorClass := "RetriesExhausted"
			attempts := 1 + maxRetries
			if failure.IsPermanent(err) || command.IsRejected(err) {
				errorClass = "PermanentFailure"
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
				return nil, fmt.Errorf("record to ledger.dlq_entries: %w", recErr)
			}
			return nil, nil
		}
	}
}

// ConsumerMiddlewares returns the canonical outermost-first middleware stack:
// Durable DLQ -> Bounded Retry -> Panic Recovery.
func ConsumerMiddlewares(pool *pgxpool.Pool, q *dlqpostgres.DLQ, queueName, topic string, maxRetries int) []message.HandlerMiddleware {
	retryMW := middleware.Retry{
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
	return []message.HandlerMiddleware{
		NewWatermillDLQMiddleware(pool, q, queueName, topic, maxRetries),
		retryMW.Middleware,
		middleware.Recoverer,
	}
}

// NewWatermillRedriver returns a dlq.Redriver that replays messages over NATS JetStream.
func NewWatermillRedriver(pub message.Publisher) dlq.Redriver {
	return dlq.RedriverFunc(func(_ context.Context, entry dlq.Entry) error {
		var meta EnvelopeMeta
		if err := json.Unmarshal(entry.Metadata, &meta); err != nil {
			return fmt.Errorf("decode envelope metadata: %w", err)
		}
		if meta.Topic == "" {
			return errors.New("envelope metadata missing topic")
		}
		replayed := message.NewMessage(entry.OriginalID, entry.Payload)
		for k, v := range meta.Headers {
			replayed.Metadata.Set(k, v)
		}
		replayed.Metadata.Set(redrivenFromHeader, entry.ID.String())
		return pub.Publish(meta.Topic, replayed)
	})
}
