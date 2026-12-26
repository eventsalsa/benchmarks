package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
)

// ClassifyError maps internal domain and encryption errors to coarse public boundary sentinels wrapped as rejections.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidPatientDetails), errors.Is(err, domain.ErrInvalidQueueInput):
		return command.Reject(public.ErrInvalidInput)
	case errors.Is(err, domain.ErrEmailAlreadyRegistered):
		return command.Reject(public.ErrEmailAlreadyExists)
	case errors.Is(err, domain.ErrPatientNotFound):
		return command.Reject(public.ErrPatientNotFound)
	case errors.Is(err, domain.ErrPatientDataErased), errors.Is(err, encryption.ErrKeyDestroyed):
		return command.Reject(public.ErrPatientErased)
	case errors.Is(err, domain.ErrCredentialNotFound):
		return command.Reject(public.ErrCredentialNotFound)
	case errors.Is(err, domain.ErrInvalidCredential):
		return command.Reject(public.ErrCredentialInvalid)
	case errors.Is(err, domain.ErrQueueEntryNotFound):
		return command.Reject(public.ErrQueueEntryNotFound)
	case errors.Is(err, domain.ErrActiveQueueEntryExists):
		return command.Reject(public.ErrActiveQueueEntry)
	case errors.Is(err, domain.ErrQueueEntryNotWaiting),
		errors.Is(err, domain.ErrQueueEntryNotCalled),
		errors.Is(err, domain.ErrQueueEntryNotCancelable):
		return command.Reject(public.ErrInvalidQueueState)
	default:
		return err
	}
}
