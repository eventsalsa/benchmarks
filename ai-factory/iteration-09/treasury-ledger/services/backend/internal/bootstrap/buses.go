package bootstrap

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	compliancecqrs "example.com/treasury-ledger/internal/component/compliance/infra/cqrs"
	ledgercqrs "example.com/treasury-ledger/internal/component/ledger/infra/cqrs"
	transferscqrs "example.com/treasury-ledger/internal/component/transfers/infra/cqrs"
)

type buses struct {
	commands *command.Bus
	queries  *query.Bus
}

func buildBuses(core *core, hooks Hooks) (*buses, error) {
	commandMiddlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	commandMiddlewares = append(commandMiddlewares, hooks.CommandMiddlewares...)
	commandMiddlewares = append(commandMiddlewares, command.RetryMiddleware(command.RetryConfig{
		RetryIf: func(err error) bool {
			return transferscqrs.IsRetryable(err) || ledgercqrs.IsRetryable(err) || compliancecqrs.IsRetryable(err)
		},
		MaxAttempts: 3,
		BaseBackoff: 5 * time.Millisecond,
		MaxBackoff:  50 * time.Millisecond,
	}))
	commandBus, err := command.NewBus(
		command.WithMiddleware(commandMiddlewares...),
		command.WithErrorClassifier(func(err error) error {
			return transferscqrs.ClassifyError(ledgercqrs.ClassifyError(compliancecqrs.ClassifyError(err)))
		}),
	)
	if err != nil {
		return nil, err
	}
	queryBus, err := query.NewBus(query.WithMiddleware(
		query.ObservabilityMiddleware(),
		query.DisallowInCommandMiddleware(),
	))
	if err != nil {
		return nil, err
	}
	if err := transferscqrs.RegisterHandlers(commandBus, core.transferStores, core.pool, core.keyStore); err != nil {
		return nil, err
	}
	if err := ledgercqrs.RegisterHandlers(commandBus, core.ledgerStores); err != nil {
		return nil, err
	}
	if err := compliancecqrs.RegisterHandlers(commandBus, core.complianceStores); err != nil {
		return nil, err
	}
	if err := transferscqrs.RegisterQueries(queryBus, core.pool); err != nil {
		return nil, err
	}
	if err := ledgercqrs.RegisterQueries(queryBus, core.pool); err != nil {
		return nil, err
	}
	if err := compliancecqrs.RegisterQueries(queryBus, core.pool); err != nil {
		return nil, err
	}
	return &buses{commands: commandBus, queries: queryBus}, nil
}
