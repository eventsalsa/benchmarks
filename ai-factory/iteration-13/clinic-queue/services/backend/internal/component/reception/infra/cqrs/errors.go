package cqrs

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/public"
)

type handlerFunc[C any] func(context.Context, C) error

func (f handlerFunc[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

// ClassifyError maps reception domain refusal sentinels to deterministic command rejections
// wrapping compact public boundary errors.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidPatientDetails),
		errors.Is(err, domain.ErrInvalidCheckInRequest),
		errors.Is(err, domain.ErrInvalidRoomCode),
		errors.Is(err, domain.ErrInvalidCredentialRequest),
		errors.Is(err, domain.ErrInvalidPriorityEscalation),
		errors.Is(err, domain.ErrInvalidEscalationReason):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidInput, err))
	case errors.Is(err, domain.ErrDuplicatePatientEmail),
		errors.Is(err, domain.ErrPatientAlreadyCheckedIn),
		errors.Is(err, domain.ErrNoWaitingPatients),
		errors.Is(err, domain.ErrEntryCannotBeCancelled),
		errors.Is(err, domain.ErrEntryNotCalled),
		errors.Is(err, domain.ErrEntryNotWaiting):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrConflict, err))
	case errors.Is(err, domain.ErrPatientNotFound),
		errors.Is(err, domain.ErrEntryNotFound),
		errors.Is(err, domain.ErrCredentialNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrNotFound, err))
	case errors.Is(err, domain.ErrPatientNotActive):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInactive, err))
	case errors.Is(err, domain.ErrCredentialRevoked),
		errors.Is(err, domain.ErrCredentialExpired),
		errors.Is(err, domain.ErrKioskPriorityNotAllowed):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrUnauthorized, err))
	default:
		return err
	}
}

// IsRetryable returns true strictly for transient optimistic concurrency conflicts.
func IsRetryable(err error) bool {
	return cqrspostgres.IsConcurrencyConflict(err)
}
