package cqrs

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/public"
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
	case errors.Is(err, domain.ErrInvalidPatientDetails):
		return errors.Join(public.ErrPatientValidation, err), true
	case errors.Is(err, domain.ErrPatientAlreadyRegistered):
		return errors.Join(public.ErrPatientAlreadyRegistered, err), true
	case errors.Is(err, domain.ErrPhoneAlreadyInUse):
		return errors.Join(public.ErrPhoneAlreadyInUse, err), true
	case errors.Is(err, domain.ErrPatientErased):
		return errors.Join(public.ErrPatientErased, encryption.ErrKeyDestroyed, err), true
	case errors.Is(err, domain.ErrUnknownPatient):
		return errors.Join(public.ErrPatientNotFound, err), true
	case errors.Is(err, domain.ErrInvalidContactPhone):
		return errors.Join(public.ErrPatientValidation, err), true
	case errors.Is(err, domain.ErrInvalidPriority):
		return errors.Join(public.ErrQueueEntryValidation, err), true
	case errors.Is(err, domain.ErrInvalidQueueEntry):
		return errors.Join(public.ErrQueueEntryValidation, err), true
	case errors.Is(err, domain.ErrQueueEntryAlreadyCheckedIn):
		return errors.Join(public.ErrQueueEntryConflict, err), true
	case errors.Is(err, domain.ErrUnknownQueueEntry):
		return errors.Join(public.ErrQueueEntryNotFound, err), true
	case errors.Is(err, domain.ErrQueueEntryCancelled),
		errors.Is(err, domain.ErrQueueEntryCalled),
		errors.Is(err, domain.ErrQueueEntryNoShow):
		return errors.Join(public.ErrQueueEntryConflict, err), true
	case errors.Is(err, domain.ErrInvalidRoom):
		return errors.Join(public.ErrQueueEntryValidation, err), true
	case errors.Is(err, domain.ErrInvalidCancelReason):
		return errors.Join(public.ErrQueueEntryValidation, err), true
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
