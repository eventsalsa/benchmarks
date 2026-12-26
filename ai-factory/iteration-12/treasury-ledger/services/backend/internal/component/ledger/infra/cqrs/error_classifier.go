package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
)

// ClassifyError maps ledger domain sentinels to coarse public boundary errors
// wrapped with command.Reject.
func ClassifyError(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, domain.ErrInvalidAccount):
		return command.Reject(public.ErrInvalidAccount)
	case errors.Is(err, domain.ErrInvalidEntry),
		errors.Is(err, domain.ErrCurrencyMismatch):
		return command.Reject(public.ErrInvalidEntry)
	case errors.Is(err, domain.ErrAccountNotFound):
		return command.Reject(public.ErrNotFound)
	case errors.Is(err, domain.ErrAccountExists):
		return command.Reject(public.ErrConflict)
	case errors.As(err, &pgErr) && pgErr.Code == "23505":
		return command.Reject(public.ErrConflict)
	default:
		return nil
	}
}

// IsRetryable reports whether err is a transient concurrency conflict worth retrying.
func IsRetryable(err error) bool {
	return errors.Is(err, store.ErrOptimisticConcurrency)
}
