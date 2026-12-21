package bootstrap

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	infraqrs "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/cqrs"
	persistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
)

func newCommandBus(
	extraMiddlewares []command.Middleware,
	pool *pgxpool.Pool,
	outbox persistence.OutboxWriter,
) (*command.Bus, error) {
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	middlewares = append(middlewares, extraMiddlewares...)
	middlewares = append(middlewares, command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: 3,
		BaseBackoff: 10 * time.Millisecond,
		MaxBackoff:  100 * time.Millisecond,
		RetryIf: func(err error) bool {
			return !command.IsRejected(err)
		},
	}))
	bus, err := command.NewBus(
		command.WithErrorClassifier(infraqrs.ClassifyError),
		command.WithMiddleware(middlewares...),
	)
	if err != nil {
		return nil, err
	}
	if err := infraqrs.RegisterCommandHandlers(bus, pool, outbox); err != nil {
		return nil, err
	}
	return bus, nil
}

func newQueryBus(pool *pgxpool.Pool) (*query.Bus, error) {
	bus, err := query.NewBus(
		query.WithMiddleware(
			query.ObservabilityMiddleware(),
			query.DisallowInCommandMiddleware(),
		),
	)
	if err != nil {
		return nil, err
	}
	if err := infraqrs.RegisterQueryHandlers(bus, pool); err != nil {
		return nil, err
	}
	return bus, nil
}
