// Package cqrs wires command/query handlers, error classification, and public<->domain
// adapters for the ledger bounded context.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
)

// ClassifyError maps ledger domain sentinel errors into public boundary sentinels
// wrapped with command.Reject so the command bus never retries business refusals.
func ClassifyError(err error) error {
	if err == nil || command.IsRejected(err) {
		return err
	}
	switch {
	case errors.Is(err, domain.ErrInvalidAccountRequest):
		return command.Reject(public.ErrInvalidAccountRequest)
	case errors.Is(err, domain.ErrDuplicateAccount):
		return command.Reject(public.ErrDuplicateAccount)
	case errors.Is(err, domain.ErrAccountNotFound):
		return command.Reject(public.ErrAccountNotFound)
	case errors.Is(err, domain.ErrAccountNotActive):
		return command.Reject(public.ErrAccountNotActive)
	case errors.Is(err, domain.ErrAccountNonZeroBalance):
		return command.Reject(public.ErrAccountNonZeroBalance)
	case errors.Is(err, domain.ErrUnbalancedJournalEntry):
		return command.Reject(public.ErrUnbalancedJournalEntry)
	case errors.Is(err, domain.ErrCurrencyMismatch):
		return command.Reject(public.ErrCurrencyMismatch)
	case errors.Is(err, domain.ErrAccountNotFoundOrInactive):
		return command.Reject(public.ErrAccountNotFoundOrInactive)
	default:
		return err
	}
}
