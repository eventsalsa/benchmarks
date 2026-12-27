// Package cqrs adapts reception public Protobuf contracts and domain deciders to command.Bus and query.Bus.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
)

// ClassifyError maps reception domain refusal sentinels to command.Reject(public.Err...).
// Transient infrastructure faults (such as persistence.ErrConcurrencyConflict) return nil
// so RetryMiddleware handles them.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidPatientDetails),
		errors.Is(err, domain.ErrInvalidQueuePriority),
		errors.Is(err, domain.ErrInvalidTriageEscalation),
		errors.Is(err, domain.ErrInvalidClinicDay),
		errors.Is(err, domain.ErrInvalidKioskCredentialParameters):
		return command.Reject(public.ErrInvalidInput)
	case errors.Is(err, domain.ErrKioskNormalPriorityOnly):
		return command.Reject(public.ErrForbidden)
	case errors.Is(err, domain.ErrPatientNotFound),
		errors.Is(err, domain.ErrPatientNotFoundOrErased),
		errors.Is(err, domain.ErrQueueEntryNotFound),
		errors.Is(err, domain.ErrNoWaitingPatientInQueue):
		return command.Reject(public.ErrNotFound)
	case errors.Is(err, domain.ErrDuplicatePatientIdentity),
		errors.Is(err, domain.ErrPatientAlreadyActiveInQueue),
		errors.Is(err, domain.ErrQueueEntryNotWaiting),
		errors.Is(err, domain.ErrQueueEntryCannotBeCancelled),
		errors.Is(err, domain.ErrQueueEntryMustBeCalledBeforeNoShow):
		return command.Reject(public.ErrConflict)
	case errors.Is(err, domain.ErrInvalidOrInactiveKioskCredential):
		return command.Reject(public.ErrUnauthorized)
	default:
		return nil
	}
}

// IsRetryable reports whether err is a transient concurrency conflict safe to retry.
func IsRetryable(err error) bool {
	return errors.Is(err, persistence.ErrConcurrencyConflict)
}
