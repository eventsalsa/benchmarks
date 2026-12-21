package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
)

func translateError(err error) error {
	if err == nil {
		return nil
	}
	if cqrspostgres.IsConcurrencyConflict(err) {
		return errors.Join(public.ErrConcurrencyConflict, err)
	}
	if mapped, ok := mapDomainError(err); ok {
		return mapped
	}
	if errors.Is(err, encryption.ErrKeyDestroyed) {
		return errors.Join(public.ErrPatientErased, err)
	}
	if errors.Is(err, encryption.ErrKeyNotFound) {
		return errors.Join(public.ErrPatientNotFound, err)
	}
	return err
}

func mapDomainError(err error) (error, bool) {
	switch {
	case errors.Is(err, domain.ErrInvalidConsultationRequest):
		return errors.Join(public.ErrInvalidRequest, err), true
	case errors.Is(err, domain.ErrUnknownConsultation):
		return errors.Join(public.ErrConsultationNotFound, err), true
	case errors.Is(err, domain.ErrConsultationCompleted):
		return errors.Join(public.ErrConsultationConflict, err), true
	case errors.Is(err, domain.ErrInvalidBillingReference):
		return errors.Join(public.ErrInvalidRequest, err), true
	case errors.Is(err, domain.ErrInvalidClinicalNote):
		return errors.Join(public.ErrInvalidRequest, err), true
	case errors.Is(err, domain.ErrInvalidOutcome):
		return errors.Join(public.ErrInvalidRequest, err), true
	case errors.Is(err, domain.ErrPatientErased):
		return errors.Join(public.ErrPatientErased, encryption.ErrKeyDestroyed, err), true
	case errors.Is(err, domain.ErrConsultationRedacted):
		return errors.Join(public.ErrConsultationRedacted, err), true
	case errors.Is(err, domain.ErrInvalidFollowUpSchedule),
		errors.Is(err, domain.ErrInvalidFollowUpCancellation):
		return errors.Join(public.ErrInvalidRequest, err), true
	case errors.Is(err, domain.ErrUnknownFollowUp):
		return errors.Join(public.ErrFollowUpNotFound, err), true
	case errors.Is(err, domain.ErrFollowUpAlreadyScheduled),
		errors.Is(err, domain.ErrFollowUpCancelled):
		return errors.Join(public.ErrFollowUpConflict, err), true
	default:
		return nil, false
	}
}

func checkActivePatientKey(
	ctx context.Context,
	tx pgx.Tx,
	keyStore *encryptionpostgres.Store,
	patientID string,
) error {
	_, err := keyStore.GetActiveKey(ctx, tx, "patient", patientID)
	if err == nil {
		return nil
	}
	if !errors.Is(err, encryption.ErrKeyNotFound) {
		return err
	}
	destroyed, destroyedErr := keyStore.IsDestroyed(ctx, tx, "patient", patientID)
	if destroyedErr != nil {
		return destroyedErr
	}
	if destroyed {
		return errors.Join(public.ErrPatientErased, encryption.ErrKeyDestroyed)
	}
	return public.ErrPatientNotFound
}
