package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	public "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public"
)

// ClassifyError maps every domain refusal sentinel to its public sentinel and
// marks it rejected so delivery edges and broker retry filters distinguish
// business rejections from infrastructure faults.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidCopyID):
		return command.Reject(public.ErrInvalidCopyID)
	case errors.Is(err, domain.ErrInvalidISBN):
		return command.Reject(public.ErrInvalidISBN)
	case errors.Is(err, domain.ErrBlankTitle):
		return command.Reject(public.ErrBlankTitle)
	case errors.Is(err, domain.ErrCopyMetadataConflict):
		return command.Reject(public.ErrCopyMetadataConflict)
	case errors.Is(err, domain.ErrCopyNotFound):
		return command.Reject(public.ErrCopyNotFound)
	case errors.Is(err, domain.ErrInvalidLoanID):
		return command.Reject(public.ErrInvalidLoanID)
	case errors.Is(err, domain.ErrInvalidPatronID):
		return command.Reject(public.ErrInvalidPatronID)
	case errors.Is(err, domain.ErrInvalidLoanDuration):
		return command.Reject(public.ErrInvalidLoanDuration)
	case errors.Is(err, domain.ErrCopyAlreadyCheckedOut):
		return command.Reject(public.ErrCopyAlreadyCheckedOut)
	case errors.Is(err, domain.ErrCopyNotCheckedOut):
		return command.Reject(public.ErrCopyNotCheckedOut)
	case errors.Is(err, domain.ErrWrongBorrowerOrLoan):
		return command.Reject(public.ErrWrongBorrowerOrLoan)
	case errors.Is(err, domain.ErrInvalidLateDays):
		return command.Reject(public.ErrInvalidLateDays)
	case errors.Is(err, domain.ErrInvalidFeeAmount):
		return command.Reject(public.ErrInvalidFeeAmount)
	case errors.Is(err, domain.ErrInvalidTimestamp):
		return command.Reject(public.ErrInvalidTimestamp)
	case errors.Is(err, domain.ErrInvalidReservationID):
		return command.Reject(public.ErrInvalidReservationID)
	case errors.Is(err, domain.ErrCopyReservedForAnotherPatron):
		return command.Reject(public.ErrCopyReservedForAnotherPatron)
	case errors.Is(err, domain.ErrPatronAlreadyReserved):
		return command.Reject(public.ErrPatronAlreadyReserved)
	case errors.Is(err, domain.ErrReservationConflict):
		return command.Reject(public.ErrReservationConflict)
	case errors.Is(err, domain.ErrReservationNotFound):
		return command.Reject(public.ErrReservationNotFound)
	case errors.Is(err, domain.ErrWrongReservationPatron):
		return command.Reject(public.ErrWrongReservationPatron)
	case errors.Is(err, domain.ErrReservationAlreadyClaimed):
		return command.Reject(public.ErrReservationAlreadyClaimed)
	case errors.Is(err, domain.ErrReservationNotReady):
		return command.Reject(public.ErrReservationNotReady)
	default:
		return err
	}
}
