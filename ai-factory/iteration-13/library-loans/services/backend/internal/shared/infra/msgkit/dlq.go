package msgkit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
)

const redrivenFromHeader = "dlq_redriven_from"

type permanentError struct{ err error }

func (e permanentError) Error() string { return e.err.Error() }
func (e permanentError) Unwrap() error { return e.err }

// Permanent wraps err so retry middleware skips retries and DLQ records PermanentFailure.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return permanentError{err: err}
}

// IsPermanent reports whether err represents a non-retryable permanent failure.
func IsPermanent(err error) bool {
	var pe permanentError
	return errors.As(err, &pe) || command.IsRejected(err)
}

// WatermillEnvelopeMeta preserves routing info for faithful DLQ redrive.
type WatermillEnvelopeMeta struct {
	Headers map[string]string `json:"headers,omitempty"`
	Topic   string            `json:"topic"`
}

// NewRetryMiddleware builds bounded exponential backoff retry middleware.
func NewRetryMiddleware(maxRetries int) middleware.Retry {
	return middleware.Retry{
		MaxRetries:          maxRetries,
		InitialInterval:     50 * time.Millisecond,
		MaxInterval:         1 * time.Second,
		Multiplier:          2,
		RandomizationFactor: 0.5,
		ShouldRetry: func(p middleware.RetryParams) bool {
			return p.Err != nil &&
				!errors.Is(p.Err, context.Canceled) &&
				!errors.Is(p.Err, context.DeadlineExceeded) &&
				!IsPermanent(p.Err)
		},
	}
}

// NewWatermillDLQMiddleware captures poisoned/exhausted messages durably into PostgreSQL.
// Propagates Record errors so the broker Nacks rather than silently dropping messages.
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

			errorClass := "RetriesExhausted"
			attempts := 1 + maxRetries
			if IsPermanent(err) {
				errorClass = "PermanentFailure"
				attempts = 1
			}
			subjectID := orig.Metadata.Get("subject_id")
			if subjectID == "" {
				subjectID = orig.Metadata.Get("patron_id")
			}

			// Use detached context so transient handler deadline doesn't drop DLQ capture.
			recCtx, cancel := context.WithTimeout(context.WithoutCancel(orig.Context()), 5*time.Second)
			defer cancel()

			origID := orig.UUID
			idempKey := queueName + ":" + origID
			if origID == "" {
				origID = uuid.NewString()
				idempKey = "" // Do not silently deduplicate distinct headerless poison messages.
			}

			_, recErr := q.Record(recCtx, pool, dlq.NewEntry{
				Queue:          queueName,
				Source:         topic,
				OriginalID:     origID,
				IdempotencyKey: idempKey,
				SubjectID:      subjectID,
				ErrorClass:     errorClass,
				ErrorMessage:   err.Error(),
				Attempts:       attempts,
				Payload:        orig.Payload,
				Metadata:       meta,
			})
			if recErr != nil {
				return nil, fmt.Errorf("record to dlq (%s): %w", queueName, recErr)
			}
			return nil, nil
		}
	}
}

// NewWatermillRedriver replays a DLQ entry back to its original broker topic.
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
