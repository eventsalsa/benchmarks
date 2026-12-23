package cqrs

import (
	"context"
	"errors"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"github.com/jackc/pgx/v5"

	domain "clinicqueue.dev/backend/internal/component/consultation/domain"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/consultation/public/commands/v1"
)

type ScheduleFollowUpHandler struct {
	bundle *conspersistence.Bundle
}

func NewScheduleFollowUpHandler(bundle *conspersistence.Bundle) *ScheduleFollowUpHandler {
	return &ScheduleFollowUpHandler{bundle: bundle}
}

func (h *ScheduleFollowUpHandler) Handle(ctx context.Context, cmd publiccommands.ScheduleFollowUp) error {
	schedule := domain.ScheduleFollowUp{
		FollowUpID:   cmd.FollowUpID,
		PatientID:    cmd.PatientID,
		ClinicianID:  cmd.ClinicianID,
		ScheduledFor: cmd.ScheduledFor,
		ScheduledAt:  cmd.ScheduledAt,
	}
	if err := domain.ValidateScheduleFollowUp(schedule); err != nil {
		return err
	}
	followUpID := strings.TrimSpace(cmd.FollowUpID)
	patientID := strings.TrimSpace(cmd.PatientID)
	return cqrspostgres.InTx(ctx, h.bundle.Pool, func(ctx context.Context, tx pgx.Tx) error {
		var status string
		err := tx.QueryRow(ctx, `
			SELECT status FROM consultation.consultation_patient_directory
			WHERE patient_id = $1 FOR UPDATE`, patientID).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrConsultationPatientNotFound
		}
		if err != nil {
			return err
		}
		if status != "registered" {
			return domain.ErrConsultationPatientErased
		}
		events, version, err := h.bundle.FollowUps.LoadTx(ctx, tx, followUpID)
		if err != nil {
			return err
		}
		state := domain.FoldFollowUpState(followUpID, events)
		domainEvents, err := domain.DecideScheduleFollowUp(state, schedule)
		if err != nil {
			return err
		}
		if len(domainEvents) == 0 {
			return nil
		}
		return h.bundle.FollowUps.AppendTx(ctx, tx, followUpID, version, domainEvents)
	})
}
