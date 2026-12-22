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

// CancelCheckInHandler cancels an active queue check-in.
type CancelCheckInHandler struct {
	DB           eventsalsaenc.TxBeginner
	QueueEntries *eventsalsaenc.EventRepository[v1.Event]
	Snapshots    *snapshot.Repository[domain.QueueEntryState]
	Keys         *persistence.Keys
}

// Handle executes CancelCheckIn in one explicit transaction.
func (h *CancelCheckInHandler) Handle(ctx context.Context, cmd pubcommands.CancelCheckIn) error {
	domainCmd := domain.CancelCheckIn{QueueEntryID: cmd.QueueEntryID, CancelledAt: cmd.CancelledAt}
	return eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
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
		emitted, err := domain.DecideCancelCheckIn(state, domainCmd)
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
