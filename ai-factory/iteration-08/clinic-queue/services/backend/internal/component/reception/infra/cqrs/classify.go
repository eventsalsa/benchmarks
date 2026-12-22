package cqrs

import (
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/public"
)

// ClassifyError maps reception domain and encryption refusals onto published errors.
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
	case errors.Is(err, domain.ErrPatientNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrPatientNotFound, err))
	case errors.Is(err, public.ErrPatientNotFound):
		return command.Reject(err)
	case errors.Is(err, domain.ErrQueueEntryNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrQueueEntryNotFound, err))
	case errors.Is(err, public.ErrQueueEntryNotFound):
		return command.Reject(err)
	case errors.Is(err, domain.ErrQueueEntryNotActive):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrQueueEntryNotActive, err))
	case errors.Is(err, public.ErrQueueEntryNotActive):
		return command.Reject(err)
	case errors.Is(err, domain.ErrQueueEntryPatientMismatch):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrQueueEntryPatientMismatch, err))
	case errors.Is(err, public.ErrQueueEntryPatientMismatch):
		return command.Reject(err)
	case errors.Is(err, domain.ErrKioskTokenNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrKioskTokenNotFound, err))
	case errors.Is(err, public.ErrKioskTokenNotFound):
		return command.Reject(err)
	case errors.Is(err, domain.ErrKioskTokenNotActive):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrKioskTokenNotActive, err))
	case errors.Is(err, public.ErrKioskTokenNotActive):
		return command.Reject(err)
	default:
		return err
	}
}
