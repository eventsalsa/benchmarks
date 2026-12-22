package cqrs

import (
	"context"
	"errors"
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

// CheckInPatientHandler encrypts secondary-aggregate PII with the patient's active DEK.
type CheckInPatientHandler struct {
	DB           eventsalsaenc.TxBeginner
	QueueEntries *eventsalsaenc.EventRepository[v1.Event]
	Snapshots    *snapshot.Repository[domain.QueueEntryState]
	Keys         *persistence.Keys
}

// Handle executes CheckInPatient in one explicit transaction after verifying the patient key.
func (h *CheckInPatientHandler) Handle(ctx context.Context, cmd pubcommands.CheckInPatient) error {
	domainCmd := domain.CheckInPatient{
		QueueEntryID: cmd.QueueEntryID,
		PatientID:    cmd.PatientID,
		DisplayName:  cmd.DisplayName,
		Reason:       cmd.Reason,
		CheckedInAt:  cmd.CheckedInAt,
	}
	return eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		destroyed, err := h.Keys.Store.IsDestroyed(ctx, tx, persistence.PatientKeyScope, cmd.PatientID)
		if err != nil {
			return err
		}
		if destroyed {
			return fmt.Errorf("%w: %w", public.ErrPatientErased, encryption.ErrKeyDestroyed)
		}
		if _, err := h.Keys.Store.GetActiveKey(ctx, tx, persistence.PatientKeyScope, cmd.PatientID); err != nil {
			if errors.Is(err, encryption.ErrKeyNotFound) {
				return public.ErrPatientNotFound
			}
			return err
		}
		events, version, err := h.QueueEntries.LoadTx(ctx, tx, cmd.QueueEntryID)
		if err != nil {
			return err
		}
		state := foldQueueEntryEvents(cmd.QueueEntryID, events)
		emitted, err := domain.DecideCheckInPatient(state, domainCmd)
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
