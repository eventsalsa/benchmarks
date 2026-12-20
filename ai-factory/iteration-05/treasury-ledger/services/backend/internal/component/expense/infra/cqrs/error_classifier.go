package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
)

func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	if isDomainRejection(err) {
		return command.Reject(err)
	}
	return err
}

func isDomainRejection(err error) bool {
	return errors.Is(err, domain.ErrInvalidAmount) ||
		errors.Is(err, domain.ErrInvalidCurrency) ||
		errors.Is(err, domain.ErrEmptyDescription) ||
		errors.Is(err, domain.ErrExpenseAlreadyExists) ||
		errors.Is(err, domain.ErrExpenseNotFound) ||
		errors.Is(err, domain.ErrExpenseNotPending) ||
		errors.Is(err, domain.ErrWrongEmployee) ||
		errors.Is(err, domain.ErrEmptyMerchant) ||
		errors.Is(err, domain.ErrDuplicateLineConflict) ||
		errors.Is(err, domain.ErrTotalExceedsLimit) ||
		errors.Is(err, domain.ErrSelfApprovalForbidden) ||
		errors.Is(err, domain.ErrExpenseAlreadyRejected) ||
		errors.Is(err, domain.ErrSelfRejectionForbidden) ||
		errors.Is(err, domain.ErrEmptyReason) ||
		errors.Is(err, domain.ErrExpenseAlreadyApproved) ||
		errors.Is(err, domain.ErrInvalidCostCenter)
}
