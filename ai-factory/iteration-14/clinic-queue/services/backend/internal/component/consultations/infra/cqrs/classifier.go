// Package cqrs adapts consultations public Protobuf contracts and domain deciders to command.Bus and query.Bus.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
)

// ClassifyError maps consultations domain refusal sentinels to command.Reject(public.Err...).
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidConsultationInput),
		errors.Is(err, domain.ErrInvalidOutcomeCode),
		errors.Is(err, domain.ErrInvalidReferralDetails):
		return command.Reject(public.ErrInvalidInput)
	case errors.Is(err, domain.ErrConsultationNotAwaitingStart),
		errors.Is(err, domain.ErrConsultationNotInProgress),
		errors.Is(err, domain.ErrOutcomeRequiredBeforeCompletion):
		return command.Reject(public.ErrConflict)
	case errors.Is(err, domain.ErrPatientPersonalDataErased):
		return command.Reject(public.ErrPersonalDataErased)
	case errors.Is(err, public.ErrNotFound):
		return command.Reject(public.ErrNotFound)
	default:
		return nil
	}
}

// IsRetryable reports whether err is a transient concurrency conflict safe to retry.
func IsRetryable(err error) bool {
	return errors.Is(err, persistence.ErrConcurrencyConflict)
}
