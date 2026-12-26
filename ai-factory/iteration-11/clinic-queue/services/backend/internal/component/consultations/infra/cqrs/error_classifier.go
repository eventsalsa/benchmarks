package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
)

// ClassifyError maps internal domain and encryption errors to coarse public boundary sentinels wrapped as rejections.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidConsultationInput), errors.Is(err, domain.ErrOutcomeRequired):
		return command.Reject(public.ErrInvalidInput)
	case errors.Is(err, domain.ErrConsultationNotFound):
		return command.Reject(public.ErrConsultationNotFound)
	case errors.Is(err, domain.ErrConsultationNotPrepared), errors.Is(err, domain.ErrConsultationNotInProgress):
		return command.Reject(public.ErrInvalidConsultationState)
	case errors.Is(err, domain.ErrPatientDataErased), errors.Is(err, encryption.ErrKeyDestroyed):
		return command.Reject(public.ErrPatientErased)
	default:
		return err
	}
}
