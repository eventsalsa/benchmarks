package cqrs

import (
	"context"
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

// CompleteConsultationHandler completes an active consultation idempotently.
type CompleteConsultationHandler struct {
	DB            eventsalsaenc.TxBeginner
	Consultations *eventsalsaenc.EventRepository[v1.Event]
	Snapshots     *snapshot.Repository[domain.ConsultationState]
	Keys          *persistence.Keys
}

// Handle executes CompleteConsultation in one explicit transaction.
func (h *CompleteConsultationHandler) Handle(ctx context.Context, cmd pubcommands.CompleteConsultation) error {
	domainCmd := domain.CompleteConsultation{ConsultationID: cmd.ConsultationID, CompletedAt: cmd.CompletedAt}
	return eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		events, version, err := h.Consultations.LoadTx(ctx, tx, cmd.ConsultationID)
		if err != nil {
			return err
		}
		state := foldConsultation(cmd.ConsultationID, events)
		if state.PatientID != "" {
			destroyed, err := h.Keys.Store.IsDestroyed(ctx, tx, persistence.PatientKeyScope, state.PatientID)
			if err != nil {
				return err
			}
			if destroyed {
				return fmt.Errorf("%w: %w", public.ErrPatientErased, encryption.ErrKeyDestroyed)
			}
		}
		emitted, err := domain.DecideCompleteConsultation(state, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		if err := h.Consultations.AppendTx(ctx, tx, cmd.ConsultationID, version, emitted); err != nil {
			return err
		}
		nextState := advanceConsultation(state, emitted)
		return h.Snapshots.Save(ctx, tx, cmd.ConsultationID, version+int64(len(emitted)), nextState)
	})
}
