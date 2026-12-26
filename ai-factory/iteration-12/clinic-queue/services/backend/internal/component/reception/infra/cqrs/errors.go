// Package cqrs implements command/query handlers, error classification, and public-contract adapters for reception.
package cqrs

import (
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
)

// ClassifyError maps reception domain sentinels and encryption erasure faults
// to coarse rejected public boundary errors.
func ClassifyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidPatientDetails),
		errors.Is(err, domain.ErrInvalidQueueDate),
		errors.Is(err, domain.ErrInvalidPriority),
		errors.Is(err, domain.ErrInvalidReason),
		errors.Is(err, domain.ErrInvalidExpiry):
		return command.Reject(public.ErrInvalidInput)

	case errors.Is(err, domain.ErrPatientNotFound),
		errors.Is(err, domain.ErrTicketNotFound),
		errors.Is(err, domain.ErrCredentialNotFound):
		return command.Reject(public.ErrNotFound)

	case errors.Is(err, domain.ErrDuplicateEmail),
		errors.Is(err, domain.ErrPatientAlreadyActive),
		errors.Is(err, domain.ErrQueueEmpty),
		errors.Is(err, domain.ErrTicketNotCancellable),
		errors.Is(err, domain.ErrTicketNotCalled):
		return command.Reject(public.ErrConflict)

	case errors.Is(err, domain.ErrPatientAlreadyErased),
		errors.Is(err, domain.ErrPatientErased),
		errors.Is(err, encryption.ErrKeyDestroyed):
		return command.Reject(public.ErrErased)

	case errors.Is(err, domain.ErrCredentialInvalid),
		errors.Is(err, domain.ErrCredentialExpired),
		errors.Is(err, domain.ErrCredentialRevoked):
		return command.Reject(public.ErrUnauthorized)

	default:
		return nil
	}
}
