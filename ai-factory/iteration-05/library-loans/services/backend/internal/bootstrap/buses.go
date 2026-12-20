package bootstrap

import (
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	lendingcqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/infra/cqrs"
)

func newCommandBus(extraMiddlewares []command.Middleware) (*command.Bus, error) {
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	middlewares = append(middlewares, extraMiddlewares...)
	middlewares = append(middlewares, command.RetryMiddleware(command.RetryConfig{
		RetryIf: func(err error) bool {
			return !command.IsRejected(err) && errors.Is(err, persistence.ErrConcurrencyConflict)
		},
		MaxAttempts: 4,
		BaseBackoff: 10 * time.Millisecond,
		MaxBackoff:  50 * time.Millisecond,
	}))
	return command.NewBus(
		command.WithMiddleware(middlewares...),
		command.WithErrorClassifier(lendingcqrs.NewErrorClassifier()),
	)
}

func newQueryBus() (*query.Bus, error) {
	return query.NewBus(query.WithMiddleware(
		query.ObservabilityMiddleware(),
		query.DisallowInCommandMiddleware(),
	))
}
