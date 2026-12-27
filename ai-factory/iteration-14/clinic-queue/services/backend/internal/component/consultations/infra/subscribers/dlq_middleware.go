// Package subscribers implements durable broker consumers and Inbound ACLs for consultations.
package subscribers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
)

// WatermillEnvelopeMeta preserves original topic and headers for DLQ redrive.
type WatermillEnvelopeMeta struct {
	Headers map[string]string `json:"headers,omitempty"`
	Topic   string            `json:"topic"`
}

// PermanentError marks decode/contract/validation errors so bounded retry skips them immediately.
type PermanentError struct {
	Err error
}

// Error implements error.
func (e PermanentError) Error() string { return e.Err.Error() }

// Unwrap returns the wrapped error.
func (e PermanentError) Unwrap() error { return e.Err }

// IsPermanent reports whether err should skip retries and route directly to the DLQ.
func IsPermanent(err error) bool {
	var pe PermanentError
	return errors.As(err, &pe) || command.IsRejected(err)
}

// NewDLQMiddleware mounts outermost per subscriber handler:
// Durable Poison Sink -> Bounded Retry -> Panic Recovery -> Handler.
func NewDLQMiddleware(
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
				return nil, fmt.Errorf("marshal dlq metadata: %w", marshalErr)
			}

			errorClass := dlq.ErrorClassRetriesExhausted
			attempts := 1 + maxRetries
			if IsPermanent(err) {
				errorClass = dlq.ErrorClassPermanent
				attempts = 1
			}
			msgID := orig.UUID
			if msgID == "" {
				msgID = uuid.NewString()
			}
			_, recErr := q.Record(orig.Context(), pool, dlq.NewEntry{
				Queue:          queueName,
				Source:         topic,
				OriginalID:     msgID,
				IdempotencyKey: queueName + ":" + msgID,
				SubjectID:      subjectIDFromMetadata(orig.Metadata),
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

// NewBoundedRetryMiddleware retries transient infrastructure errors with jittered exponential backoff.
func NewBoundedRetryMiddleware(maxRetries int) message.HandlerMiddleware {
	retryMW := middleware.Retry{
		MaxRetries:          maxRetries,
		InitialInterval:     50 * time.Millisecond,
		MaxInterval:         500 * time.Millisecond,
		Multiplier:          2,
		RandomizationFactor: 0.5,
		ShouldRetry: func(p middleware.RetryParams) bool {
			return p.Err != nil &&
				!errors.Is(p.Err, context.Canceled) &&
				!errors.Is(p.Err, context.DeadlineExceeded) &&
				!IsPermanent(p.Err)
		},
	}
	return retryMW.Middleware
}

// subjectIDFromMetadata reads the opaque patient_id header case-insensitively because
// NATS MIME headers canonicalize "patient_id" to "Patient_id" on the wire.
func subjectIDFromMetadata(md message.Metadata) string {
	if v := md.Get("patient_id"); v != "" {
		return v
	}
	for k, v := range md {
		if strings.EqualFold(k, "patient_id") && v != "" {
			return v
		}
	}
	return ""
}
