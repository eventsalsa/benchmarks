// Package cqrs wires expenses public commands and queries onto the domain aggregate and read model.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public"
)

// ClassifyError maps expenses errors onto public sentinels and command rejections.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	if cqrspostgres.IsConcurrencyConflict(err) {
		return public.ErrConcurrencyConflict
	}
	if mapped, ok := publicSentinel(err); ok {
		return command.Reject(mapped)
	}
	return err
}

func publicSentinel(err error) (error, bool) {
	switch {
	case errors.Is(err, domain.ErrInvalidExpenseID):
		return public.ErrInvalidExpenseID, true
	case errors.Is(err, domain.ErrInvalidEmployeeID):
		return public.ErrInvalidEmployeeID, true
	case errors.Is(err, domain.ErrAmountMustBePositive):
		return public.ErrAmountMustBePositive, true
	case errors.Is(err, domain.ErrUnsupportedCurrency):
		return public.ErrUnsupportedCurrency, true
	case errors.Is(err, domain.ErrDescriptionRequired):
		return public.ErrDescriptionRequired, true
	case errors.Is(err, domain.ErrExpenseAlreadySubmitted):
		return public.ErrExpenseAlreadySubmitted, true
	case errors.Is(err, domain.ErrExpenseNotFound):
		return public.ErrExpenseNotFound, true
	case errors.Is(err, domain.ErrExpenseNotPending):
		return public.ErrExpenseNotPending, true
	case errors.Is(err, domain.ErrWrongEmployee):
		return public.ErrWrongEmployee, true
	case errors.Is(err, domain.ErrInvalidReceiptID):
		return public.ErrInvalidReceiptID, true
	case errors.Is(err, domain.ErrFilenameRequired):
		return public.ErrFilenameRequired, true
	case errors.Is(err, domain.ErrInvalidApproverID):
		return public.ErrInvalidApproverID, true
	case errors.Is(err, domain.ErrSelfApprovalForbidden):
		return public.ErrSelfApprovalForbidden, true
	case errors.Is(err, domain.ErrExpenseAlreadyApproved):
		return public.ErrExpenseAlreadyApproved, true
	case errors.Is(err, domain.ErrExpenseAlreadyRejected):
		return public.ErrExpenseAlreadyRejected, true
	case errors.Is(err, domain.ErrRejectionReasonRequired):
		return public.ErrRejectionReasonRequired, true
	default:
		return nil, false
	}
}
