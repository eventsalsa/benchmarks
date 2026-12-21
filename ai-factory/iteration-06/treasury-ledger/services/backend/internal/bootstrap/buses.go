package bootstrap

import (
	"errors"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	expensescqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/infra/cqrs"
	expensespublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
	payoutscqrs "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/infra/cqrs"
	payoutspublic "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/public"
)

const (
	commandMaxAttempts = 4
	commandBaseBackoff = 10 * time.Millisecond
	commandMaxBackoff  = 100 * time.Millisecond
)

func newCommandBus(hooks Hooks) (*command.Bus, error) {
	middlewares := []command.Middleware{
		command.ObservabilityMiddleware(),
		command.DisallowNestedCommandMiddleware(),
	}
	if hooks.CommandMiddleware != nil {
		middlewares = append(middlewares, hooks.CommandMiddleware)
	}
	middlewares = append(middlewares, command.RetryMiddleware(command.RetryConfig{
		MaxAttempts: commandMaxAttempts,
		BaseBackoff: commandBaseBackoff,
		MaxBackoff:  commandMaxBackoff,
		RetryIf:     isRetryableCommandError,
	}))
	return command.NewBus(
		command.WithMiddleware(middlewares...),
		command.WithErrorClassifier(classifyCommandError),
	)
}

func classifyCommandError(err error) error {
	if err == nil {
		return nil
	}
	if mapped := expensescqrs.ClassifyError(err); mapped != err {
		return mapped
	}
	if mapped := payoutscqrs.ClassifyError(err); mapped != err {
		return mapped
	}
	return err
}

func isRetryableCommandError(err error) bool {
	return errors.Is(err, expensespublic.ErrConcurrencyConflict) ||
		errors.Is(err, payoutspublic.ErrConcurrencyConflict)
}

func newQueryBus() (*query.Bus, error) {
	return query.NewBus(query.WithMiddleware(
		query.ObservabilityMiddleware(),
		query.DisallowInCommandMiddleware(),
	))
}
