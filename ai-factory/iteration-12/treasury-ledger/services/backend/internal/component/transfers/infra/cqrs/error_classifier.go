package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
)

// ClassifyError maps transfers domain sentinels to coarse public boundary errors
// wrapped with command.Reject.
func ClassifyError(err error) error {
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, domain.ErrInvalidTransfer),
		errors.Is(err, domain.ErrInvalidProviderCall):
		return command.Reject(public.ErrInvalidTransfer)
	case errors.Is(err, domain.ErrTransferNotFound):
		return command.Reject(public.ErrNotFound)
	case errors.Is(err, domain.ErrAlreadyExists),
		errors.Is(err, domain.ErrAlreadySettled),
		errors.Is(err, domain.ErrAlreadyFailed),
		errors.Is(err, domain.ErrSettlementConflict):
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
