// Package cqrs wires command/query handlers, error classification, and public<->domain
// adapters for the transfers bounded context.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
)

// ClassifyError maps transfers domain sentinel errors into public boundary sentinels
// wrapped with command.Reject so the command bus never retries business refusals.
func ClassifyError(err error) error {
	if err == nil || command.IsRejected(err) {
		return err
	}
	switch {
	case errors.Is(err, domain.ErrInvalidTransferRequest):
		return command.Reject(public.ErrInvalidTransferRequest)
	case errors.Is(err, domain.ErrDuplicateIdempotencyKey):
		return command.Reject(public.ErrDuplicateIdempotencyKey)
	case errors.Is(err, domain.ErrTransferNotFound):
		return command.Reject(public.ErrTransferNotFound)
	case errors.Is(err, domain.ErrTransferNotPending):
		return command.Reject(domain.ErrTransferNotPending)
	case errors.Is(err, domain.ErrTransferNotSettleable):
		return command.Reject(public.ErrTransferNotSettleable)
	case errors.Is(err, domain.ErrAmountOrCurrencyMismatch):
		return command.Reject(public.ErrAmountOrCurrencyMismatch)
	case errors.Is(err, domain.ErrTransferAlreadyFinalized):
		return command.Reject(public.ErrTransferAlreadyFinalized)
	case errors.Is(err, domain.ErrTransferNotCancellable):
		return command.Reject(public.ErrTransferNotCancellable)
	case errors.Is(err, domain.ErrTransferNotPendingApproval):
		return command.Reject(public.ErrTransferNotPendingApproval)
	case errors.Is(err, domain.ErrSelfApprovalForbidden):
		return command.Reject(public.ErrSelfApprovalForbidden)
	case errors.Is(err, domain.ErrInvalidReversalRequest):
		return command.Reject(public.ErrInvalidReversalRequest)
	case errors.Is(err, domain.ErrTransferNotReversible):
		return command.Reject(public.ErrTransferNotReversible)
	default:
		return err
	}
}
