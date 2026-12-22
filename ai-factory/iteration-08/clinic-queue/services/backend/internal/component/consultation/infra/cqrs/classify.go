package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"clinic-queue/backend/internal/component/consultation/domain"
	"clinic-queue/backend/internal/component/consultation/public"
)

// ClassifyError maps consultation domain and encryption refusals onto published errors.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, public.ErrPatientErased):
		return command.Reject(err)
	case errors.Is(err, encryption.ErrKeyDestroyed):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrPatientErased, err))
	case errors.Is(err, domain.ErrPatientErased):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrPatientErased, err))
	case errors.Is(err, domain.ErrConsultationNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrConsultationNotFound, err))
	case errors.Is(err, public.ErrConsultationNotFound):
		return command.Reject(err)
	case errors.Is(err, domain.ErrConsultationCompleted):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrConsultationCompleted, err))
	case errors.Is(err, public.ErrConsultationCompleted):
		return command.Reject(err)
	case errors.Is(err, domain.ErrConsultationPatientMismatch):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrConsultationPatientMismatch, err))
	case errors.Is(err, public.ErrConsultationPatientMismatch):
		return command.Reject(err)
	case errors.Is(err, public.ErrPatientNotFound):
		return command.Reject(err)
	case errors.Is(err, public.ErrFollowUpNotFound):
		return command.Reject(err)
	default:
		return err
	}
}
