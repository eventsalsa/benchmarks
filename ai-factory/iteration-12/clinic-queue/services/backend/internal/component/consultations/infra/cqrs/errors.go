// Package cqrs implements command/query handlers, error classification, and public-contract adapters for consultations.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
)

// ClassifyError maps consultations domain sentinels and encryption erasure faults
// to coarse rejected public boundary errors.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidConsultationDetails),
		errors.Is(err, domain.ErrEmptyNotes),
		errors.Is(err, domain.ErrInvalidOutcome):
		return command.Reject(public.ErrInvalidInput)

	case errors.Is(err, domain.ErrConsultationNotFound):
		return command.Reject(public.ErrNotFound)

	case errors.Is(err, domain.ErrTicketNotCalled),
		errors.Is(err, domain.ErrConsultationAlreadyStarted),
		errors.Is(err, domain.ErrConsultationNotActive),
		errors.Is(err, domain.ErrOutcomeNotRecorded):
		return command.Reject(public.ErrConflict)

	case errors.Is(err, domain.ErrPatientErased),
		errors.Is(err, encryption.ErrKeyDestroyed):
		return command.Reject(public.ErrErased)

	default:
		return nil
	}
}
