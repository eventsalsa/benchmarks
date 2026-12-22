package cqrs

import (
	"context"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/consultation/domain"
	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
	"clinic-queue/backend/internal/component/consultation/infra/persistence"
	pubcommands "clinic-queue/backend/internal/component/consultation/public/commands"
)

// CacheInvalidator scrubs cached plaintext DEKs after key deletion commits.
type CacheInvalidator interface {
	Invalidate()
}

// ErasePatientRecordsHandler crypto-shreds consultation DEKs, snapshots, and read-model PII atomically.
type ErasePatientRecordsHandler struct {
	DB            eventsalsaenc.TxBeginner
	Consultations *eventsalsaenc.EventRepository[v1.Event]
	Keys          *persistence.Keys
	Snapshots     snapshot.Store
	Invalidator   CacheInvalidator
}

// Handle executes ErasePatientRecords and invalidates the caching keyring strictly post-commit.
func (h *ErasePatientRecordsHandler) Handle(ctx context.Context, cmd pubcommands.ErasePatientRecords) error {
	domainCmd := domain.ErasePatientRecords{PatientID: cmd.PatientID, ErasedAt: cmd.ErasedAt}
	streamID := eraseStreamID(cmd.PatientID)
	err := eventsalsaenc.InTx(ctx, h.DB, func(ctx context.Context, tx pgx.Tx) error {
		events, version, err := h.Consultations.LoadTx(ctx, tx, streamID)
		if err != nil {
			return err
		}
		state := foldConsultation(streamID, events)
		emitted, err := domain.DecideErasePatientRecords(state, domainCmd)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}
		if err := h.Consultations.AppendTx(ctx, tx, streamID, version, emitted); err != nil {
			return err
		}
		if err := h.Keys.Store.DestroyKeys(ctx, tx, persistence.PatientKeyScope, cmd.PatientID); err != nil {
			return err
		}
		consultationIDs, err := consultationIDsForPatientTx(ctx, tx, cmd.PatientID)
		if err != nil {
			return err
		}
		for _, consultationID := range consultationIDs {
			if err := h.Snapshots.Delete(ctx, tx, "consultation", consultationID); err != nil {
				return err
			}
		}
		followUpIDs, err := followUpIDsForPatientTx(ctx, tx, cmd.PatientID)
		if err != nil {
			return err
		}
		for _, followUpID := range followUpIDs {
			if err := h.Snapshots.Delete(ctx, tx, "follow_up", followUpID); err != nil {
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

func consultationIDsForPatientTx(ctx context.Context, tx pgx.Tx, patientID string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT consultation_id FROM consultation.consultations WHERE patient_id = $1`, patientID)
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

func followUpIDsForPatientTx(ctx context.Context, tx pgx.Tx, patientID string) ([]string, error) {
	rows, err := tx.Query(ctx, `SELECT follow_up_id FROM consultation.follow_ups WHERE patient_id = $1`, patientID)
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
