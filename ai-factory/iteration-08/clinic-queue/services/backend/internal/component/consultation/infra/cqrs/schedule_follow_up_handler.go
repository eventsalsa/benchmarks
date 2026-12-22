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

// ScheduleFollowUpHandler schedules an encrypted follow-up for an existing patient key.
type ScheduleFollowUpHandler struct {
	DB        eventsalsaenc.TxBeginner
	FollowUps *eventsalsaenc.EventRepository[v1.Event]
	Snapshots *snapshot.Repository[domain.FollowUpState]
	Keys      *persistence.Keys
}

// Handle executes ScheduleFollowUp in one explicit transaction without creating patient keys.
func (h *ScheduleFollowUpHandler) Handle(ctx context.Context, cmd pubcommands.ScheduleFollowUp) error {
	domainCmd := domain.ScheduleFollowUp{
		FollowUpID:     cmd.FollowUpID,
		PatientID:      cmd.PatientID,
		ConsultationID: cmd.ConsultationID,
		Reason:         cmd.Reason,
		ScheduledFor:   cmd.ScheduledFor,
		ScheduledAt:    cmd.ScheduledAt,
	}
	return eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		destroyed, err := h.Keys.Store.IsDestroyed(ctx, tx, persistence.PatientKeyScope, cmd.PatientID)
		if err != nil {
			return err
		}
		if destroyed {
			return fmt.Errorf("%w: %w", public.ErrPatientErased, encryption.ErrKeyDestroyed)
		}
		events, version, err := h.FollowUps.LoadTx(ctx, tx, cmd.FollowUpID)
		if err != nil {
			return err
		}
		state := foldFollowUp(cmd.FollowUpID, events)
		emitted, err := domain.DecideScheduleFollowUp(state, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		if _, err := h.Keys.Store.GetActiveKey(ctx, tx, persistence.PatientKeyScope, cmd.PatientID); err != nil {
			if errors.Is(err, encryption.ErrKeyNotFound) {
				return public.ErrPatientNotFound
			}
			return err
		}
		if err := h.FollowUps.AppendTx(ctx, tx, cmd.FollowUpID, version, emitted); err != nil {
			return err
		}
		nextState := advanceFollowUp(state, emitted)
		return h.Snapshots.Save(ctx, tx, cmd.FollowUpID, version+int64(len(emitted)), nextState)
	})
}
