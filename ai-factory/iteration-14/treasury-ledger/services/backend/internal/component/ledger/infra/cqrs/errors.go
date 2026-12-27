package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	"github.com/example/treasury-ledger/services/backend/internal/shared/pgerr"
)

// ClassifyError maps expected ledger domain refusals and unique violations
// into command.Reject errors so retries run only on transient infrastructure faults.
func ClassifyError(err error) error {
	if err == nil || command.IsRejected(err) {
		return nil
	}
	if pgerr.IsUniqueViolation(err) {
		return command.Reject(errors.Join(public.ErrConflict, err))
	}
	switch {
	case errors.Is(err, domain.ErrInvalidAccountRequest),
		errors.Is(err, domain.ErrInvalidJournalEntry),
		errors.Is(err, domain.ErrUnbalancedJournalEntry),
		errors.Is(err, domain.ErrCurrencyMismatch):
		return command.Reject(errors.Join(public.ErrInvalidRequest, err))
	case errors.Is(err, domain.ErrAccountNotFound):
		return command.Reject(errors.Join(public.ErrNotFound, err))
	case errors.Is(err, domain.ErrDuplicateAccountCode),
		errors.Is(err, domain.ErrAccountAlreadyClosed),
		errors.Is(err, domain.ErrAccountBalanceNonZero),
		errors.Is(err, domain.ErrAccountNotFoundOrClosed),
		errors.Is(err, domain.ErrJournalEntryConflict):
		return command.Reject(errors.Join(public.ErrConflict, err))
	default:
		return nil
	}
}

// IsRetryable reports whether an error is a transient concurrency conflict safe to retry.
func IsRetryable(err error) bool {
	if err == nil || command.IsRejected(err) {
		return false
	}
	return cqrspostgres.IsConcurrencyConflict(err)
}
