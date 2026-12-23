package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/kek"
	"github.com/jackc/pgx/v5"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
)

type ErasePatientHandler struct {
	bundle   *recpersistence.Bundle
	keyCache *kek.CachingKeyring
}

func NewErasePatientHandler(bundle *recpersistence.Bundle, keyCache *kek.CachingKeyring) *ErasePatientHandler {
	return &ErasePatientHandler{bundle: bundle, keyCache: keyCache}
}

func (h *ErasePatientHandler) Handle(ctx context.Context, cmd publiccommands.ErasePatient) error {
	patientID := strings.TrimSpace(cmd.PatientID)
	erased := false
	err := cqrspostgres.InTx(ctx, h.bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var lockedStatus string
		err := tx.QueryRow(ctx, `
			SELECT status FROM reception.patient_directory
			WHERE patient_id = $1 FOR UPDATE`, patientID).Scan(&lockedStatus)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		events, version, err := h.bundle.Patients.LoadTx(ctx, tx, patientID)
		if err != nil {
			return err
		}
		state := domain.FoldPatientState(patientID, events)
		domainEvents, err := domain.DecideErasePatient(state, domain.ErasePatient{
			PatientID: patientID,
			ErasedAt:  cmd.ErasedAt,
		})
		if err != nil {
			return err
		}
		if len(domainEvents) == 0 {
			return nil
		}
		if err := h.bundle.KeyStore.DestroyKeys(ctx, tx, recpersistence.PatientKeyScope, patientID); err != nil {
			return err
		}
		if err := h.bundle.Patients.AppendTx(ctx, tx, patientID, version, domainEvents); err != nil {
			return err
		}
		erased = true
		return nil
	})
	if err == nil && erased && h.keyCache != nil {
		h.keyCache.Invalidate()
	}
	return err
}
