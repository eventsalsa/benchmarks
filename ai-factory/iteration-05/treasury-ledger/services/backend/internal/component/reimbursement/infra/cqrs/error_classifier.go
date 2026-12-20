package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain"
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
		errors.Is(err, domain.ErrPayoutNotFound) ||
		errors.Is(err, domain.ErrPayoutAlreadyFailed) ||
		errors.Is(err, domain.ErrEmptyBankReference) ||
		errors.Is(err, domain.ErrPayoutAlreadySucceeded) ||
		errors.Is(err, domain.ErrEmptyFailureReason) ||
		errors.Is(err, domain.ErrInvalidCostCenter)
}
