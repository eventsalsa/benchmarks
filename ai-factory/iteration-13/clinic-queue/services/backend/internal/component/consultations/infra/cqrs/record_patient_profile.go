package cqrs

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
)

// RecordPatientProfileHandler handles policy-only RecordPatientProfile commands.
type RecordPatientProfileHandler struct {
	db        cqrspostgres.TxBeginner
	repo      *cqrspostgres.EventRepository[any]
	keyStore  *encpostgres.Store
	snapStore snapshot.Store
	snapCodec snapshot.Codec[domain.PatientRecord]
	snapPol   snapshot.Policy
}

// NewRecordPatientProfileHandler constructs RecordPatientProfileHandler.
func NewRecordPatientProfileHandler(
	db cqrspostgres.TxBeginner,
	repo *cqrspostgres.EventRepository[any],
	keyStore *encpostgres.Store,
	snapStore snapshot.Store,
	snapCodec snapshot.Codec[domain.PatientRecord],
	snapPol snapshot.Policy,
) *RecordPatientProfileHandler {
	return &RecordPatientProfileHandler{
		db:        db,
		repo:      repo,
		keyStore:  keyStore,
		snapStore: snapStore,
		snapCodec: snapCodec,
		snapPol:   snapPol,
	}
}

// Handle creates the patient DEK in consultations strictly on initial profile creation.
func (h *RecordPatientProfileHandler) Handle(ctx context.Context, cmd domain.RecordPatientProfile) error {
	if _, err := uuid.Parse(cmd.PatientID); err != nil {
		return domain.ErrInvalidPatientProfile
	}
	return cqrspostgres.InTx(ctx, h.db, func(txCtx context.Context, tx pgx.Tx) error {
		// Serialize against ErasePatientData.
		var erased bool
		lockErr := tx.QueryRow(txCtx, `
			SELECT erased FROM consultations.patient_profiles WHERE patient_id = $1 FOR UPDATE
		`, cmd.PatientID).Scan(&erased)
		if lockErr != nil && !errors.Is(lockErr, pgx.ErrNoRows) {
			return fmt.Errorf("lock patient_profiles: %w", lockErr)
		}
		if lockErr == nil && erased {
			return nil
		}

		history, ver, err := h.repo.LoadTx(txCtx, tx, cmd.PatientID)
		if err != nil {
			return err
		}
		state := foldEvents(domain.InitialPatientRecord(cmd.PatientID), history, domain.EvolvePatientRecord)

		emitted, err := domain.DecideRecordPatientProfile(state, cmd)
		if err != nil || len(emitted) == 0 {
			return err
		}

		destroyed, err := h.keyStore.IsDestroyed(txCtx, tx, concrypto.ScopePatientData, cmd.PatientID)
		if err != nil {
			return fmt.Errorf("check key tombstone: %w", err)
		}
		if destroyed {
			return nil
		}
		if _, err := h.keyStore.CreateKey(txCtx, tx, concrypto.ScopePatientData, cmd.PatientID); err != nil {
			if errors.Is(err, encryption.ErrKeyDestroyed) {
				return nil
			}
			return fmt.Errorf("create consultations patient DEK: %w", err)
		}

		if err := h.repo.AppendTx(txCtx, tx, cmd.PatientID, ver, emitted); err != nil {
			return err
		}
		newState := foldEvents(state, emitted, domain.EvolvePatientRecord)
		return saveSnapshotIfDue(
			txCtx, tx, h.snapStore, h.snapCodec, h.snapPol,
			persistence.StreamTypePatientRecord, cmd.PatientID, persistence.SnapshotSchemaVersion,
			ver, 0, int64(len(emitted)), newState,
		)
	})
}
