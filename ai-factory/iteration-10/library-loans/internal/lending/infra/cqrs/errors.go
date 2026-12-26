package lendingcqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"library-loans/internal/lending/domain"
	"library-loans/internal/lending/public"
)

// ClassifyError maps domain business refusals to public stdlib sentinels
// wrapped with command.Reject so delivery edges and broker retry filters
// distinguish rejections from transient infrastructure faults.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, persistence.ErrEmptyTargetID),
		errors.Is(err, domain.ErrInvalidPatronInput),
		errors.Is(err, domain.ErrInvalidCopyInput),
		errors.Is(err, domain.ErrInvalidLoanInput),
		errors.Is(err, domain.ErrInvalidLateFeeInput),
		errors.Is(err, domain.ErrInvalidAuditEntryInput):
		return command.Reject(public.ErrInvalidInput)
	case errors.Is(err, domain.ErrEmailAlreadyRegistered):
		return command.Reject(public.ErrEmailAlreadyRegistered)
	case errors.Is(err, domain.ErrPatronKeyDestroyed):
		return command.Reject(public.ErrPatronKeyDestroyed)
	case errors.Is(err, domain.ErrPatronNotFound):
		return command.Reject(public.ErrPatronNotFound)
	case errors.Is(err, domain.ErrPatronErased):
		return command.Reject(public.ErrPatronErased)
	case errors.Is(err, domain.ErrPatronSuspended):
		return command.Reject(public.ErrPatronSuspended)
	case errors.Is(err, domain.ErrPatronNotSuspended):
		return command.Reject(public.ErrPatronNotSuspended)
	case errors.Is(err, domain.ErrCopyAlreadyExists):
		return command.Reject(public.ErrCopyAlreadyExists)
	case errors.Is(err, domain.ErrCopyNotFound):
		return command.Reject(public.ErrCopyNotFound)
	case errors.Is(err, domain.ErrCopyNotAvailable):
		return command.Reject(public.ErrCopyNotAvailable)
	case errors.Is(err, domain.ErrCopyNotBorrowed):
		return command.Reject(public.ErrCopyNotBorrowed)
	case errors.Is(err, domain.ErrLoanNotFound):
		return command.Reject(public.ErrLoanNotFound)
	case errors.Is(err, domain.ErrLoanAlreadyReturned):
		return command.Reject(public.ErrLoanAlreadyReturned)
	case errors.Is(err, domain.ErrInvalidReturnCondition):
		return command.Reject(public.ErrInvalidReturnCondition)
	case errors.Is(err, domain.ErrLateFeeNotFound):
		return command.Reject(public.ErrLateFeeNotFound)
	default:
		return err
	}
}
