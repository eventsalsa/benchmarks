package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/kek"
	"github.com/jackc/pgx/v5"

	domain "clinicqueue.dev/backend/internal/component/consultation/domain"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/consultation/public/commands/v1"
)

type EraseConsultationPatientHandler struct {
	bundle   *conspersistence.Bundle
	keyCache *kek.CachingKeyring
}

func NewEraseConsultationPatientHandler(bundle *conspersistence.Bundle, keyCache *kek.CachingKeyring) *EraseConsultationPatientHandler {
	return &EraseConsultationPatientHandler{bundle: bundle, keyCache: keyCache}
}

func (h *EraseConsultationPatientHandler) Handle(ctx context.Context, cmd publiccommands.EraseConsultationPatient) error {
	patientID := strings.TrimSpace(cmd.PatientID)
	erased := false
	err := cqrspostgres.InTx(ctx, h.bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var lockedStatus string
		err := tx.QueryRow(ctx, `
			SELECT status FROM consultation.consultation_patient_directory
			WHERE patient_id = $1 FOR UPDATE`, patientID).Scan(&lockedStatus)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		events, version, err := h.bundle.ConsultationPatient.LoadTx(ctx, tx, patientID)
		if err != nil {
			return err
		}
		state := domain.FoldConsultationPatientState(patientID, events)
		domainEvents, err := domain.DecideEraseConsultationPatient(state, domain.EraseConsultationPatient{
			PatientID: patientID,
			ErasedAt:  cmd.ErasedAt,
		})
		if err != nil {
			return err
		}
		if len(domainEvents) == 0 {
			return nil
		}
		if err := h.bundle.KeyStore.DestroyKeys(ctx, tx, conspersistence.PatientKeyScope, patientID); err != nil {
			return err
		}
		if err := h.bundle.ConsultationPatient.AppendTx(ctx, tx, patientID, version, domainEvents); err != nil {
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
