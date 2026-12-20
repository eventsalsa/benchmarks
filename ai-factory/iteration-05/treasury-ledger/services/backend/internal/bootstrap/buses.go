package bootstrap

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	expensecqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/infra/cqrs"
	reimbursementcqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/infra/cqrs"
)

const (
	commandRetryMaxAttempts = 5
	commandRetryBaseBackoff = 5 * time.Millisecond
	commandRetryMaxBackoff  = 50 * time.Millisecond
)

func newCommandBus(inner ...command.Middleware) (*command.Bus, error) {
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	middlewares = append(middlewares, inner...)
	middlewares = append(middlewares, command.RetryMiddleware(command.RetryConfig{
		RetryIf:     cqrspostgres.IsConcurrencyConflict,
		MaxAttempts: commandRetryMaxAttempts,
		BaseBackoff: commandRetryBaseBackoff,
		MaxBackoff:  commandRetryMaxBackoff,
	}))
	return command.NewBus(
		command.WithMiddleware(middlewares...),
		command.WithErrorClassifier(classifyCommandError),
	)
}

func newQueryBus() (*query.Bus, error) {
	return query.NewBus(query.WithMiddleware(
		query.ObservabilityMiddleware(),
		query.DisallowInCommandMiddleware(),
	))
}

func classifyCommandError(err error) error {
	err = expensecqrs.ClassifyError(err)
	return reimbursementcqrs.ClassifyError(err)
}
