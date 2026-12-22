package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"

	"treasury-ledger/backend/internal/component/expenses/domain"
	"treasury-ledger/backend/internal/component/expenses/public"
)

// ClassifyError maps expenses domain sentinels to public sentinels marked as command rejections.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidExpense):
		return reject(public.ErrInvalidExpense, err)
	case errors.Is(err, domain.ErrExpenseAlreadyExists):
		return reject(public.ErrExpenseAlreadyExists, err)
	case errors.Is(err, domain.ErrExpenseNotFound):
		return reject(public.ErrExpenseNotFound, err)
	case errors.Is(err, domain.ErrExpenseFinalized):
		return reject(public.ErrExpenseFinalized, err)
	case errors.Is(err, domain.ErrInvalidReceipt):
		return reject(public.ErrInvalidReceipt, err)
	case errors.Is(err, domain.ErrInvalidApprover):
		return reject(public.ErrInvalidApprover, err)
	case errors.Is(err, domain.ErrSelfApprovalForbidden):
		return reject(public.ErrSelfApprovalForbidden, err)
	case errors.Is(err, domain.ErrReceiptRequired):
		return reject(public.ErrReceiptRequired, err)
	case errors.Is(err, domain.ErrInvalidReason):
		return reject(public.ErrInvalidReason, err)
	default:
		return nil
	}
}

func reject(publicErr error, domainErr error) error {
	return command.Reject(fmt.Errorf("%w: %w", publicErr, domainErr))
}
