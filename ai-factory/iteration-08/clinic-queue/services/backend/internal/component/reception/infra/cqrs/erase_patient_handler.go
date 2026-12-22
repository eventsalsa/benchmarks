package cqrs

import (
	"context"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/reception/domain"
	"clinic-queue/backend/internal/component/reception/domain/events/v1"
	"clinic-queue/backend/internal/component/reception/infra/persistence"
	pubcommands "clinic-queue/backend/internal/component/reception/public/commands"
)

// CacheInvalidator scrubs cached plaintext DEKs after key deletion commits.
type CacheInvalidator interface {
	Invalidate()
}

// ErasePatientHandler crypto-shreds the patient DEK, snapshots, and read-model PII atomically.
type ErasePatientHandler struct {
	DB          eventsalsaenc.TxBeginner
	Patients    *eventsalsaenc.EventRepository[v1.Event]
	Keys        *persistence.Keys
	Snapshots   snapshot.Store
	Invalidator CacheInvalidator
}

// Handle executes ErasePatient and invalidates the caching keyring strictly post-commit.
func (h *ErasePatientHandler) Handle(ctx context.Context, cmd pubcommands.ErasePatient) error {
	domainCmd := domain.ErasePatient{PatientID: cmd.PatientID, ErasedAt: cmd.ErasedAt}
	err := eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		events, version, err := h.Patients.LoadTx(ctx, tx, cmd.PatientID)
		if err != nil {
			return err
		}
		state := foldPatientEvents(cmd.PatientID, events)
		emitted, err := domain.DecideErasePatient(state, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		if err := h.Patients.AppendTx(ctx, tx, cmd.PatientID, version, emitted); err != nil {
			return err
		}
		if err := h.Keys.Store.DestroyKeys(ctx, tx, persistence.PatientKeyScope, cmd.PatientID); err != nil {
			return err
		}
		if err := h.Snapshots.Delete(ctx, tx, "patient", cmd.PatientID); err != nil {
			return err
		}
		queueIDs, err := queueEntryIDsForPatientTx(ctx, tx, cmd.PatientID)
		if err != nil {
			return err
		}
		for _, queueEntryID := range queueIDs {
			if err := h.Snapshots.Delete(ctx, tx, "queue_entry", queueEntryID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	h.Invalidator.Invalidate()
	return nil
}

func queueEntryIDsForPatientTx(ctx context.Context, tx pgx.Tx, patientID string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT queue_entry_id FROM reception.queue_entries WHERE patient_id = $1`, patientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
