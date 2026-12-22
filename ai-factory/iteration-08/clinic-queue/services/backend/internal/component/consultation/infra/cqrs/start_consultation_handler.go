package cqrs

import (
	"context"
	"errors"
	"fmt"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/consultation/domain"
	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
	"clinic-queue/backend/internal/component/consultation/infra/persistence"
	"clinic-queue/backend/internal/component/consultation/public"
	pubcommands "clinic-queue/backend/internal/component/consultation/public/commands"
)

// StartConsultationHandler creates the consultation BC's patient DEK and starts a consultation.
type StartConsultationHandler struct {
	DB            eventsalsaenc.TxBeginner
	Consultations *eventsalsaenc.EventRepository[v1.Event]
	Snapshots     *snapshot.Repository[domain.ConsultationState]
	Keys          *persistence.Keys
}

// Handle executes StartConsultation in one explicit transaction.
func (h *StartConsultationHandler) Handle(ctx context.Context, cmd pubcommands.StartConsultation) error {
	domainCmd := domain.StartConsultation{
		ConsultationID:     cmd.ConsultationID,
		PatientID:          cmd.PatientID,
		Room:               cmd.Room,
		PatientDisplayName: cmd.PatientDisplayName,
		StartedAt:          cmd.StartedAt,
	}
	return eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		destroyed, err := h.Keys.Store.IsDestroyed(ctx, tx, persistence.PatientKeyScope, cmd.PatientID)
		if err != nil {
			return err
		}
		if destroyed {
			return fmt.Errorf("%w: %w", public.ErrPatientErased, encryption.ErrKeyDestroyed)
		}
		events, version, err := h.Consultations.LoadTx(ctx, tx, cmd.ConsultationID)
		if err != nil {
			return err
		}
		state := foldConsultation(cmd.ConsultationID, events)
		emitted, err := domain.DecideStartConsultation(state, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		if _, err := h.Keys.Store.CreateKey(ctx, tx, persistence.PatientKeyScope, cmd.PatientID); err != nil {
			switch {
			case errors.Is(err, encryption.ErrKeyExists):
			case errors.Is(err, encryption.ErrKeyDestroyed):
				return fmt.Errorf("%w: %w", public.ErrPatientErased, err)
			default:
				return err
			}
		}
		if err := h.Consultations.AppendTx(ctx, tx, cmd.ConsultationID, version, emitted); err != nil {
			return err
		}
		nextState := advanceConsultation(state, emitted)
		return h.Snapshots.Save(ctx, tx, cmd.ConsultationID, version+int64(len(emitted)), nextState)
	})
}
