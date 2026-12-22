package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/public"
)

// ClassifyError maps domain and infrastructure sentinels to rejected command errors.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrCopyNotFound):
		return command.Reject(public.ErrCopyNotFound)
	case errors.Is(err, domain.ErrCopyAlreadyExists):
		return command.Reject(public.ErrCopyAlreadyExists)
	case errors.Is(err, domain.ErrCopyUnavailable):
		return command.Reject(public.ErrCopyUnavailable)
	case errors.Is(err, domain.ErrCopyNotCheckedOut):
		return command.Reject(public.ErrCopyNotCheckedOut)
	case errors.Is(err, domain.ErrNotBorrower):
		return command.Reject(public.ErrNotBorrower)
	case errors.Is(err, domain.ErrReservationAlreadyActive):
		return command.Reject(public.ErrReservationAlreadyActive)
	case errors.Is(err, domain.ErrCopyAvailableForCheckout):
		return command.Reject(public.ErrCopyAvailableForCheckout)
	case errors.Is(err, domain.ErrReservationNotFound):
		return command.Reject(public.ErrReservationNotFound)
	case errors.Is(err, domain.ErrNotReservationOwner):
		return command.Reject(public.ErrNotReservationOwner)
	case errors.Is(err, domain.ErrCopyReservedForAnotherPatron):
		return command.Reject(public.ErrCopyReservedForAnotherPatron)
	case errors.Is(err, domain.ErrInvalidISBN),
		errors.Is(err, domain.ErrInvalidTitle),
		errors.Is(err, domain.ErrNegativeDailyLateFee),
		errors.Is(err, domain.ErrInvalidMaxLoanDays),
		errors.Is(err, domain.ErrInvalidLateFeeAmount),
		errors.Is(err, domain.ErrInvalidDaysLate):
		return command.Reject(fmt.Errorf("%w: %v", public.ErrInvalidArgument, err))
	case errors.Is(err, encryption.ErrKeyDestroyed):
		return command.Reject(fmt.Errorf("%w: %v", public.ErrPatronErased, err))
	default:
		return err
	}
}
