package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public"
)

// ClassifyError maps exported domain sentinels to public rejection sentinels.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidExpense):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidExpense, err))
	case errors.Is(err, domain.ErrExpenseAlreadyExists):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrExpenseAlreadyExists, err))
	case errors.Is(err, domain.ErrExpenseNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrExpenseNotFound, err))
	case errors.Is(err, domain.ErrInvalidReceipt):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidReceipt, err))
	case errors.Is(err, domain.ErrExpenseAlreadyDecided):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrExpenseAlreadyDecided, err))
	case errors.Is(err, domain.ErrSelfApprovalForbidden):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrSelfApprovalForbidden, err))
	case errors.Is(err, domain.ErrMissingRejectionReason):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrMissingRejectionReason, err))
	case errors.Is(err, domain.ErrInvalidApprover):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidApprover, err))
	case errors.Is(err, persistence.ErrConcurrencyConflict):
		return fmt.Errorf("%w: %w", public.ErrConflict, err)
	default:
		return nil
	}
}
