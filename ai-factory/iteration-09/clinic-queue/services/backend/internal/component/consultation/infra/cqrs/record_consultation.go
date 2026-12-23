package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"github.com/jackc/pgx/v5"

	domain "clinicqueue.dev/backend/internal/component/consultation/domain"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/consultation/public/commands/v1"
)

type RecordConsultationHandler struct {
	bundle *conspersistence.Bundle
}

func NewRecordConsultationHandler(bundle *conspersistence.Bundle) *RecordConsultationHandler {
	return &RecordConsultationHandler{bundle: bundle}
}

func (h *RecordConsultationHandler) Handle(ctx context.Context, cmd publiccommands.RecordConsultation) error {
	record := domain.RecordConsultation{
		ConsultationID: cmd.ConsultationID,
		PatientID:      cmd.PatientID,
		ClinicianID:    cmd.ClinicianID,
		Notes:          cmd.Notes,
		Diagnosis:      cmd.Diagnosis,
		RecordedAt:     cmd.RecordedAt,
	}
	if err := domain.ValidateRecordConsultation(record); err != nil {
		return err
	}
	consultationID := strings.TrimSpace(cmd.ConsultationID)
	return cqrspostgres.InTx(ctx, h.bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `
			SELECT status FROM consultation.consultation_patient_directory
			WHERE patient_id = $1 FOR UPDATE`, strings.TrimSpace(cmd.PatientID)).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrConsultationPatientNotFound
		}
		if err != nil {
			return err
		}
		if status != "registered" {
			return domain.ErrConsultationPatientErased
		}
		events, version, err := h.bundle.Consultations.LoadTx(ctx, tx, consultationID)
		if err != nil {
			return err
		}
		state := domain.FoldConsultationState(consultationID, events)
		domainEvents, err := domain.DecideRecordConsultation(state, record)
		if err != nil {
			return err
		}
		if len(domainEvents) == 0 {
			return nil
		}
		if err := h.bundle.Consultations.AppendTx(ctx, tx, consultationID, version, domainEvents); err != nil {
			if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrConsultationPatientErased
			}
			return err
		}
		return nil
	})
}
