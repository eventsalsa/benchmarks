package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
)

func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	if mapped := mapDomainError(err); mapped != nil {
		return command.Reject(mapped)
	}
	if errors.Is(err, cqrspersistence.ErrConcurrencyConflict) {
		return fmt.Errorf("%w: %w", public.ErrConcurrencyConflict, err)
	}
	return err
}

func mapDomainError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidCopyDetails):
		return public.ErrInvalidCopyDetails
	case errors.Is(err, domain.ErrCopyAlreadyRegistered):
		return public.ErrCopyAlreadyRegistered
	case errors.Is(err, domain.ErrCopyNotFound):
		return public.ErrCopyNotFound
	case errors.Is(err, domain.ErrInvalidCheckout):
		return public.ErrInvalidCheckout
	case errors.Is(err, domain.ErrCopyAlreadyCheckedOut):
		return public.ErrCopyAlreadyCheckedOut
	case errors.Is(err, domain.ErrInvalidLoanDuration):
		return public.ErrInvalidLoanDuration
	case errors.Is(err, domain.ErrInvalidLoanID):
		return public.ErrInvalidLoanID
	case errors.Is(err, domain.ErrInvalidReturn):
		return public.ErrInvalidReturn
	case errors.Is(err, domain.ErrLoanNotActive):
		return public.ErrLoanNotActive
	case errors.Is(err, domain.ErrCopyReservedByOther):
		return public.ErrCopyReservedByOther
	case errors.Is(err, domain.ErrInvalidReservation):
		return public.ErrInvalidReservation
	case errors.Is(err, domain.ErrPatronAlreadyHoldsLoan):
		return public.ErrPatronAlreadyHoldsLoan
	case errors.Is(err, domain.ErrInvalidReservationID):
		return public.ErrInvalidReservationID
	case errors.Is(err, domain.ErrReservationNotFound):
		return public.ErrReservationNotFound
	case errors.Is(err, domain.ErrReservationNotOwned):
		return public.ErrReservationNotOwned
	default:
		return nil
	}
}
