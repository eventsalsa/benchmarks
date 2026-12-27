package cqrs

import (
	"context"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	dlqpostgres "eventsalsa.dev/dlq/postgres"
	"eventsalsa.dev/encryption/kek"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
)

// ErasePatientDataHandler executes atomic GDPR erasure inside consultations.
type ErasePatientDataHandler struct {
	db          cqrspostgres.TxBeginner
	repo        *cqrspostgres.EventRepository[any]
	keyStore    *encpostgres.Store
	snapStore   snapshot.Store
	dlqStore    *dlqpostgres.DLQ
	cachingRing *kek.CachingKeyring
}

// NewErasePatientDataHandler constructs ErasePatientDataHandler.
func NewErasePatientDataHandler(
	db cqrspostgres.TxBeginner,
	repo *cqrspostgres.EventRepository[any],
	keyStore *encpostgres.Store,
	snapStore snapshot.Store,
	dlqStore *dlqpostgres.DLQ,
	cachingRing *kek.CachingKeyring,
) *ErasePatientDataHandler {
	return &ErasePatientDataHandler{
		db:          db,
		repo:        repo,
		keyStore:    keyStore,
		snapStore:   snapStore,
		dlqStore:    dlqStore,
		cachingRing: cachingRing,
	}
}

// Handle destroys patient DEK (tombstone), deletes snapshots for PatientRecord and all Consultation streams,
// scrubs live projections and DLQ inside the same write tx, and invalidates KEK cache post-commit.
func (h *ErasePatientDataHandler) Handle(ctx context.Context, cmd domain.ErasePatientData) error {
	if _, err := uuid.Parse(cmd.PatientID); err != nil {
		return nil
	}
	var didErase bool
	err := cqrspostgres.InTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		// Ensure a lockable patient_profiles row exists so concurrent RecordConsultationNotes serializes against erasure.
		_, err := tx.Exec(txCtx, `
			INSERT INTO consultations.patient_profiles (patient_id, erased, stream_version)
			VALUES ($1, FALSE, 0)
			ON CONFLICT (patient_id) DO NOTHING
		`, cmd.PatientID)
		if err != nil {
			return fmt.Errorf("ensure patient_profiles lock row: %w", err)
		}
		var locked bool
		if err := tx.QueryRow(txCtx, `
			SELECT erased FROM consultations.patient_profiles WHERE patient_id = $1 FOR UPDATE
		`, cmd.PatientID).Scan(&locked); err != nil {
			return fmt.Errorf("lock patient_profiles: %w", err)
		}

		history, ver, err := h.repo.LoadTx(txCtx, tx, cmd.PatientID)
		if err != nil {
			return err
		}
		state := foldEvents(domain.InitialPatientRecord(cmd.PatientID), history, domain.EvolvePatientRecord)

		emitted, err := domain.DecideErasePatientData(state, cmd)
		if err != nil || len(emitted) == 0 {
			return err
		}

		if err := h.repo.AppendTx(txCtx, tx, cmd.PatientID, ver, emitted); err != nil {
			return err
		}
		if err := h.keyStore.DestroyKeys(txCtx, tx, concrypto.ScopePatientData, cmd.PatientID); err != nil {
			return fmt.Errorf("destroy consultations patient DEK: %w", err)
		}
		if err := h.snapStore.Delete(txCtx, tx, persistence.StreamTypePatientRecord, cmd.PatientID); err != nil {
			return fmt.Errorf("delete patient_record snapshots: %w", err)
		}

		// Delete snapshots for all consultations belonging to this patient.
		rows, err := tx.Query(txCtx, `
			SELECT consultation_id FROM consultations.consultation_summaries WHERE patient_id = $1
		`, cmd.PatientID)
		if err != nil {
			return fmt.Errorf("list patient consultations for snapshot delete: %w", err)
		}
		var consultIDs []string
		for rows.Next() {
			var cid string
			if scanErr := rows.Scan(&cid); scanErr != nil {
				rows.Close()
				return scanErr
			}
			consultIDs = append(consultIDs, cid)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, cid := range consultIDs {
			if err := h.snapStore.Delete(txCtx, tx, persistence.StreamTypeConsultation, cid); err != nil {
				return fmt.Errorf("delete consultation snapshot %s: %w", cid, err)
			}
		}

		if _, err := h.dlqStore.ScrubBySubject(txCtx, tx, cmd.PatientID); err != nil {
			return fmt.Errorf("scrub consultations DLQ: %w", err)
		}
		didErase = true
		return nil
	})
	if err == nil && didErase && h.cachingRing != nil {
		// Post-commit cache invalidation.
		h.cachingRing.Invalidate()
	}
	return err
}
