package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	publicerrors "clinicqueue.dev/backend/internal/component/reception/public/errors"
)

func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrPatientAlreadyExists):
		return command.Reject(publicerrors.ErrPatientAlreadyExists)
	case errors.Is(err, domain.ErrInvalidPatientProfile):
		return command.Reject(publicerrors.ErrInvalidPatientProfile)
	case errors.Is(err, domain.ErrDuplicatePatientEmail):
		return command.Reject(publicerrors.ErrDuplicatePatientEmail)
	case errors.Is(err, domain.ErrInvalidEraseTimestamp):
		return command.Reject(publicerrors.ErrInvalidEraseTimestamp)
	case errors.Is(err, domain.ErrPatientNotFound):
		return command.Reject(publicerrors.ErrPatientNotFound)
	case errors.Is(err, domain.ErrQueueEntryAlreadyExists):
		return command.Reject(publicerrors.ErrQueueEntryAlreadyExists)
	case errors.Is(err, domain.ErrInvalidQueueEntry):
		return command.Reject(publicerrors.ErrInvalidQueueEntry)
	case errors.Is(err, domain.ErrPatientUnavailable):
		return command.Reject(publicerrors.ErrPatientUnavailable)
	case errors.Is(err, domain.ErrDuplicateActiveTicket):
		return command.Reject(publicerrors.ErrDuplicateActiveTicket)
	case errors.Is(err, domain.ErrQueueEntryNotFound):
		return command.Reject(publicerrors.ErrQueueEntryNotFound)
	case errors.Is(err, domain.ErrQueueEntryNotWaiting):
		return command.Reject(publicerrors.ErrQueueEntryNotWaiting)
	case errors.Is(err, domain.ErrInvalidQueuePriority):
		return command.Reject(publicerrors.ErrInvalidQueuePriority)
	case errors.Is(err, domain.ErrQueueEntryTerminal):
		return command.Reject(publicerrors.ErrQueueEntryTerminal)
	case errors.Is(err, domain.ErrQueueEntryNotCalled):
		return command.Reject(publicerrors.ErrQueueEntryNotCalled)
	case errors.Is(err, domain.ErrKioskCredentialAlreadyExists):
		return command.Reject(publicerrors.ErrKioskCredentialAlreadyExists)
	case errors.Is(err, domain.ErrInvalidKioskCredential):
		return command.Reject(publicerrors.ErrInvalidKioskCredential)
	case errors.Is(err, domain.ErrKioskCredentialNotFound):
		return command.Reject(publicerrors.ErrKioskCredentialNotFound)
	case errors.Is(err, encryption.ErrKeyDestroyed), errors.Is(err, encryption.ErrKeyNotFound):
		return command.Reject(publicerrors.ErrPatientUnavailable)
	default:
		return err
	}
}
