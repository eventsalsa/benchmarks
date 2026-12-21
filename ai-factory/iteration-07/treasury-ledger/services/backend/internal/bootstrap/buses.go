package bootstrap

import (
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"
)

const (
	commandRetryMaxAttempts = 5
	commandRetryBaseBackoff = 5 * time.Millisecond
	commandRetryMaxBackoff  = 50 * time.Millisecond
)

func newCommandBus(classifier func(error) error, inner []command.Middleware) (*command.Bus, error) {
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	middlewares = append(middlewares, inner...)
	middlewares = append(middlewares, command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: commandRetryMaxAttempts,
		BaseBackoff: commandRetryBaseBackoff,
		MaxBackoff:  commandRetryMaxBackoff,
		RetryIf: func(err error) bool {
			return errors.Is(err, persistence.ErrConcurrencyConflict) ||
				errors.Is(err, store.ErrOptimisticConcurrency)
		},
	}))
	return command.NewBus(
		command.WithMiddleware(middlewares...),
		command.WithErrorClassifier(classifier),
	)
}

func newQueryBus() (*query.Bus, error) {
	return query.NewBus(query.WithMiddleware(
		query.ObservabilityMiddleware(),
		query.DisallowInCommandMiddleware(),
	))
}
