package bootstrap

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	lendingcqrs "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/cqrs"
	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
)

func NewCommandBus(inner ...command.Middleware) (*command.Bus, error) {
	retry := command.RetryMiddleware(command.RetryConfig{
		RetryIf: func(err error) bool {
			if command.IsRejected(err) {
				return false
			}
			return errors.Is(err, public.ErrConcurrencyConflict) ||
				errors.Is(err, cqrspersistence.ErrConcurrencyConflict)
		},
		MaxAttempts: 3,
		BaseBackoff: 5 * time.Millisecond,
		MaxBackoff:  50 * time.Millisecond,
	})
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(command.WithIDGenerator(uuid.NewString)),
		command.DisallowNestedCommandMiddleware(),
	}
	// Inner middleware (including test trace instrumentation) wraps retries so
	// retried commands emit a single command span.
	middlewares = append(middlewares, inner...)
	middlewares = append(middlewares, retry)
	return command.NewBus(
		command.WithMiddleware(middlewares...),
		command.WithErrorClassifier(lendingcqrs.ClassifyError),
	)
}

func NewQueryBus() (*query.Bus, error) {
	return query.NewBus(query.WithMiddleware(
		query.ObservabilityMiddleware(),
		query.DisallowInCommandMiddleware(),
	))
}
