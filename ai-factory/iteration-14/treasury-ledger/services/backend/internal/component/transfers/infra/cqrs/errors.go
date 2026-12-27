package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/transfers/public"
	"github.com/example/treasury-ledger/services/backend/internal/shared/pgerr"
)

// ClassifyError maps expected transfers domain refusals and unique violations
// into command.Reject errors so retries run only on transient infrastructure faults.
func ClassifyError(err error) error {
	if err == nil || command.IsRejected(err) {
		return nil
	}
	if pgerr.IsUniqueViolation(err) {
		return command.Reject(errors.Join(public.ErrConflict, domain.ErrDuplicateIdempotencyKey))
	}
	switch {
	case errors.Is(err, domain.ErrInvalidTransferRequest),
		errors.Is(err, domain.ErrInvalidReversalRequest):
		return command.Reject(errors.Join(public.ErrInvalidRequest, err))
	case errors.Is(err, domain.ErrTransferNotFound):
		return command.Reject(errors.Join(public.ErrNotFound, err))
	case errors.Is(err, domain.ErrDuplicateIdempotencyKey),
		errors.Is(err, domain.ErrTransferNotPendingApproval),
		errors.Is(err, domain.ErrSelfApprovalForbidden),
		errors.Is(err, domain.ErrSettlementStateConflict),
		errors.Is(err, domain.ErrSettlementMismatch),
		errors.Is(err, domain.ErrTransferAlreadyFinalized),
		errors.Is(err, domain.ErrTransferNotSettled),
		errors.Is(err, domain.ErrPostingMismatch),
		errors.Is(err, domain.ErrTransferNotReversible),
		errors.Is(err, domain.ErrReversalStateConflict),
		errors.Is(err, domain.ErrTransferNotPendingReversal):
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
