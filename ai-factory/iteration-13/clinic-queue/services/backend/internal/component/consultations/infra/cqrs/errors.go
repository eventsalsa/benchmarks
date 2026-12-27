package cqrs

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/public"
)

type handlerFunc[C any] func(context.Context, C) error

func (f handlerFunc[C]) Handle(ctx context.Context, cmd C) error { return f(ctx, cmd) }

// ClassifyError maps consultations domain refusal sentinels to deterministic command rejections.
func ClassifyError(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, domain.ErrInvalidPatientProfile),
		errors.Is(err, domain.ErrInvalidNotes),
		errors.Is(err, domain.ErrOutcomeRequired),
		errors.Is(err, domain.ErrReferralSpecialtyRequired),
		errors.Is(err, domain.ErrReferralDetailsNotAllowed):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrInvalidInput, err))
	case errors.Is(err, domain.ErrConsultationNotFound):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrNotFound, err))
	case errors.Is(err, domain.ErrConsultationNotPending),
		errors.Is(err, domain.ErrConsultationNotInProgress):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrConflict, err))
	case errors.Is(err, domain.ErrPatientErased):
		return command.Reject(fmt.Errorf("%w: %w", public.ErrErased, err))
	default:
		return err
	}
}

// IsRetryable returns true strictly for transient optimistic concurrency conflicts.
func IsRetryable(err error) bool {
	return cqrspostgres.IsConcurrencyConflict(err)
}
