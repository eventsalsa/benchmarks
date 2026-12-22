package cqrs

import (
	"context"
	"fmt"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/domain/events/v1"
	"clinic-queue/backend/internal/component/reception/infra/persistence"
	"clinic-queue/backend/internal/component/reception/public"
	pubcommands "clinic-queue/backend/internal/component/reception/public/commands"
)

// CallNextPatientHandler calls an active queue entry and emits PatientCalled.
type CallNextPatientHandler struct {
	DB           eventsalsaenc.TxBeginner
	QueueEntries *eventsalsaenc.EventRepository[v1.Event]
	Snapshots    *snapshot.Repository[domain.QueueEntryState]
	Keys         *persistence.Keys
}

// Handle executes CallNextPatient in one explicit transaction.
func (h *CallNextPatientHandler) Handle(ctx context.Context, cmd pubcommands.CallNextPatient) error {
	domainCmd := domain.CallNextPatient{
		QueueEntryID: cmd.QueueEntryID,
		PatientID:    cmd.PatientID,
		Room:         cmd.Room,
		DisplayName:  cmd.DisplayName,
		CalledAt:     cmd.CalledAt,
	}
	return eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		destroyed, err := h.Keys.Store.IsDestroyed(ctx, tx, persistence.PatientKeyScope, cmd.PatientID)
		if err != nil {
			return err
		}
		if destroyed {
			return fmt.Errorf("%w: %w", public.ErrPatientErased, encryption.ErrKeyDestroyed)
		}
		events, version, err := h.QueueEntries.LoadTx(ctx, tx, cmd.QueueEntryID)
		if err != nil {
			return err
		}
		state := foldQueueEntryEvents(cmd.QueueEntryID, events)
		if state.PatientID != "" {
			destroyed, err := h.Keys.Store.IsDestroyed(ctx, tx, persistence.PatientKeyScope, state.PatientID)
			if err != nil {
				return err
			}
			if destroyed {
				return fmt.Errorf("%w: %w", public.ErrPatientErased, encryption.ErrKeyDestroyed)
			}
		}
		emitted, err := domain.DecideCallNextPatient(state, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		if err := h.QueueEntries.AppendTx(ctx, tx, cmd.QueueEntryID, version, emitted); err != nil {
			return err
		}
		nextState := advanceQueueEntry(state, emitted)
		return h.Snapshots.Save(ctx, tx, cmd.QueueEntryID, version+int64(len(emitted)), nextState)
	})
}
