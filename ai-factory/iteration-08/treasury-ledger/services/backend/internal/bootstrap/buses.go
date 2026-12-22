package bootstrap

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/store"

	expensescqrs "treasury-ledger/backend/internal/component/expenses/infra/cqrs"
	payoutscqrs "treasury-ledger/backend/internal/component/payouts/infra/cqrs"
)

const (
	commandMaxAttempts = 3
	commandBaseBackoff = 25 * time.Millisecond
	commandMaxBackoff  = 500 * time.Millisecond
)

// NewCommandBus builds the shared command bus with canonical middleware ordering:
// Observability -> DisallowNestedCommand -> Retry.
func NewCommandBus() (*command.Bus, error) {
	return command.NewBus(
		command.WithErrorClassifier(classifyCommandError),
		command.WithMiddleware(
			command.ObservabilityMiddleware(),
			command.DisallowNestedCommandMiddleware(),
			command.RetryMiddleware(command.RetryConfig{
				RetryIf:     retryableCommandError,
				MaxAttempts: commandMaxAttempts,
				BaseBackoff: commandBaseBackoff,
				MaxBackoff:  commandMaxBackoff,
			}),
		),
	)
}

// NewQueryBus builds the shared query bus with canonical middleware ordering:
// Observability -> DisallowInCommand.
func NewQueryBus() (*query.Bus, error) {
	return query.NewBus(
		query.WithMiddleware(
			query.ObservabilityMiddleware(),
			query.DisallowInCommandMiddleware(),
		),
	)
}

func classifyCommandError(err error) error {
	if mapped := expensescqrs.ClassifyError(err); mapped != nil {
		return mapped
	}
	return payoutscqrs.ClassifyError(err)
}

func retryableCommandError(err error) bool {
	if command.IsRejected(err) {
		return false
	}
	if cqrspostgres.IsConcurrencyConflict(err) {
		return true
	}
	if errors.Is(err, store.ErrOptimisticConcurrency) {
		return true
	}
	return pgconn.SafeToRetry(err)
}
