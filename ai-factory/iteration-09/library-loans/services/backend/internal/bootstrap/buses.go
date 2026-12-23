package bootstrap

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"
	lendingcqrs "example.com/library-lending/backend/internal/component/lending/infra/cqrs"
)

func newCommandBus(deps lendingcqrs.Dependencies, inner []command.Middleware) (*command.Bus, error) {
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	middlewares = append(middlewares, inner...)
	middlewares = append(middlewares, command.RetryMiddleware(command.RetryConfig{
		RetryIf:     lendingcqrs.IsTransientError,
		MaxAttempts: 4,
		BaseBackoff: 10 * time.Millisecond,
		MaxBackoff:  100 * time.Millisecond,
	}))
	bus, err := command.NewBus(
		command.WithErrorClassifier(lendingcqrs.ClassifyCommandError),
		command.WithMiddleware(middlewares...),
	)
	if err != nil {
		return nil, err
	}
	if err := lendingcqrs.RegisterCommandHandlers(bus, deps); err != nil {
		return nil, err
	}
	return bus, nil
}

func newQueryBus(deps lendingcqrs.Dependencies) (*query.Bus, error) {
	bus, err := query.NewBus(query.WithMiddleware(
		query.ObservabilityMiddleware(),
		query.DisallowInCommandMiddleware(),
	))
	if err != nil {
		return nil, err
	}
	if err := lendingcqrs.RegisterQueryHandlers(bus, deps); err != nil {
		return nil, err
	}
	return bus, nil
}
