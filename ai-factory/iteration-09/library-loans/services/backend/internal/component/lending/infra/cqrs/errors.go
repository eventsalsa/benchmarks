package cqrs

import (
	"errors"

	cqrscommand "eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/encryption"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"example.com/library-lending/backend/internal/component/lending/public"
	"github.com/jackc/pgx/v5/pgconn"
)

// ClassifyCommandError maps domain refusals to published sentinels and marks them rejected.
func ClassifyCommandError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, cqrspersistence.ErrConcurrencyConflict) {
		return public.ErrConcurrencyConflict
	}
	if errors.Is(err, encryption.ErrKeyDestroyed) || errors.Is(err, encryption.ErrKeyNotFound) {
		return cqrscommand.Reject(public.ErrPatronContactErased)
	}
	if mapped := mapDomainError(err); mapped != nil {
		return cqrscommand.Reject(mapped)
	}
	return err
}

func mapDomainError(err error) error {
	switch {
	case errors.Is(err, domain.ErrPatronNotFound):
		return public.ErrPatronNotFound
	case errors.Is(err, domain.ErrPatronAlreadyRegistered):
		return public.ErrPatronAlreadyRegistered
	case errors.Is(err, domain.ErrInvalidFullName):
		return public.ErrInvalidFullName
	case errors.Is(err, domain.ErrInvalidEmail):
		return public.ErrInvalidEmail
	case errors.Is(err, domain.ErrInvalidPhone):
		return public.ErrInvalidPhone
	case errors.Is(err, domain.ErrPatronContactErased):
		return public.ErrPatronContactErased
	case errors.Is(err, domain.ErrPatronSuspended):
		return public.ErrPatronSuspended
	case errors.Is(err, domain.ErrCopyNotFound):
		return public.ErrCopyNotFound
	case errors.Is(err, domain.ErrCopyAlreadyExists):
		return public.ErrCopyAlreadyExists
	case errors.Is(err, domain.ErrInvalidCopyTitle):
		return public.ErrInvalidCopyTitle
	case errors.Is(err, domain.ErrCopyQuarantined):
		return public.ErrCopyQuarantined
	case errors.Is(err, domain.ErrCopyNotOnLoan):
		return public.ErrCopyNotOnLoan
	case errors.Is(err, domain.ErrCopyNotAvailable):
		return public.ErrCopyNotAvailable
	case errors.Is(err, domain.ErrLoanNotFound):
		return public.ErrLoanNotFound
	case errors.Is(err, domain.ErrLoanAlreadyExists):
		return public.ErrLoanAlreadyExists
	case errors.Is(err, domain.ErrLoanAlreadyReturned):
		return public.ErrLoanAlreadyReturned
	case errors.Is(err, domain.ErrInvalidDueDate):
		return public.ErrInvalidDueDate
	case errors.Is(err, domain.ErrInvalidReturnCondition):
		return public.ErrInvalidReturnCondition
	case errors.Is(err, domain.ErrInvalidReturnTime):
		return public.ErrInvalidReturnTime
	case errors.Is(err, domain.ErrInvalidLateFee):
		return public.ErrInvalidLateFee
	case errors.Is(err, domain.ErrLateFeeConflict):
		return public.ErrLateFeeConflict
	case errors.Is(err, domain.ErrReturnAuditConflict):
		return public.ErrReturnAuditConflict
	default:
		return nil
	}
}

// IsTransientError reports concurrency conflicts and PostgreSQL serialization/deadlock faults.
func IsTransientError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, cqrspersistence.ErrConcurrencyConflict) || errors.Is(err, public.ErrConcurrencyConflict) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "40001" || pgErr.Code == "40P01"
	}
	return false
}

func translatePersistenceError(err error) error {
	if errors.Is(err, cqrspersistence.ErrConcurrencyConflict) {
		return public.ErrConcurrencyConflict
	}
	return err
}
