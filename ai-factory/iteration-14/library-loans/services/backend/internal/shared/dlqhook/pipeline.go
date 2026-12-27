package dlqhook

import (
	"context"
	"errors"
	"time"

	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/message/router/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
)

// ErrPermanent wraps errors that must never be retried and should go straight to DLQ.
var ErrPermanent = errors.New("permanent message error")

// Permanent marks err as non-retryable.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return fmtPermanentError{err: err}
}

type fmtPermanentError struct{ err error }

func (e fmtPermanentError) Error() string { return e.err.Error() }
func (e fmtPermanentError) Unwrap() error { return e.err }
func (e fmtPermanentError) Is(target error) bool {
	return target == ErrPermanent
}

// IsPermanent reports whether err should skip retries and dead-letter immediately.
func IsPermanent(err error) bool {
	return errors.Is(err, ErrPermanent) || command.IsRejected(err)
}

// ConsumerMiddlewares returns the canonical consumer pipeline (outermost-first):
// Durable Poison Sink -> Bounded Retry -> Panic Recovery.
func ConsumerMiddlewares(
	pool *pgxpool.Pool,
	q *dlqpostgres.DLQ,
	queueName, fallbackTopic string,
	maxRetries int,
) []message.HandlerMiddleware {
	retryMW := middleware.Retry{
		MaxRetries:          maxRetries,
		InitialInterval:     50 * time.Millisecond,
		MaxInterval:         500 * time.Millisecond,
		Multiplier:          2,
		RandomizationFactor: 0.25,
		ShouldRetry: func(p middleware.RetryParams) bool {
			return p.Err != nil &&
				!errors.Is(p.Err, context.Canceled) &&
				!errors.Is(p.Err, context.DeadlineExceeded) &&
				!IsPermanent(p.Err)
		},
	}
	return []message.HandlerMiddleware{
		NewWatermillDLQMiddleware(pool, q, queueName, fallbackTopic, maxRetries, IsPermanent),
		retryMW.Middleware,
		middleware.Recoverer,
	}
}
