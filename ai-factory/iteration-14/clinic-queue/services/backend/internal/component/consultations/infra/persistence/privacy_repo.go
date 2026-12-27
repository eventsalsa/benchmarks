package persistence

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/persistence"
	encpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
)

// PrivacyStore executes GDPR erasure atomically on PatientPrivacyRecord, encryption keys,
// consultation_notes, and consultations.outcome_summary.
type PrivacyStore struct {
	rwDB        schemaiso.TxBeginner
	keyStore    *encpostgres.Store
	invalidator KeyInvalidator
}

// NewPrivacyStore constructs a PrivacyStore.
func NewPrivacyStore(rwDB schemaiso.TxBeginner, keyStore *encpostgres.Store, invalidator KeyInvalidator) *PrivacyStore {
	return &PrivacyStore{
		rwDB:        rwDB,
		keyStore:    keyStore,
		invalidator: invalidator,
	}
}

// Adapter returns a persistence.Adapter[domain.PatientPrivacyRecord, any] suitable for trace.WrapStateAdapter.
func (s *PrivacyStore) Adapter() persistence.Adapter[domain.PatientPrivacyRecord, any] {
	return persistence.NewAdapter(func(ctx context.Context, patientID string, decide func(domain.PatientPrivacyRecord) ([]any, error)) error {
		erased := false
		err := schemaiso.InTx(ctx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			// Ensure a row exists to lock deterministically across concurrent erasure/writes.
			if _, err := tx.Exec(txCtx, `
				INSERT INTO consultations.patient_privacy_records (patient_id, erased, version)
				VALUES ($1, FALSE, 1)
				ON CONFLICT (patient_id) DO NOTHING
			`, patientID); err != nil {
				return err
			}

			var (
				rec domain.PatientPrivacyRecord
				ver int64
			)
			if err := tx.QueryRow(txCtx, `
				SELECT patient_id, erased, erased_at, version
				FROM consultations.patient_privacy_records
				WHERE patient_id = $1
				FOR UPDATE
			`, patientID).Scan(&rec.PatientID, &rec.Erased, &rec.ErasedAt, &ver); err != nil {
				return err
			}

			emitted, decErr := decide(rec)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}

			ev, ok := emitted[0].(eventsv1.ConsultationPatientDataErased)
			if !ok {
				return fmt.Errorf("unexpected privacy event type %T", emitted[0])
			}

			if err := s.keyStore.DestroyKeys(txCtx, tx, PatientKeyScope, ev.PatientID); err != nil {
				return fmt.Errorf("destroy consultation patient keys: %w", err)
			}

			if _, err := tx.Exec(txCtx, `
				UPDATE consultations.patient_privacy_records
				SET erased = TRUE, erased_at = $2, version = version + 1
				WHERE patient_id = $1 AND version = $3
			`, ev.PatientID, ev.ErasedAt.UTC(), ver); err != nil {
				return err
			}

			if _, err := tx.Exec(txCtx, `
				UPDATE consultations.consultation_notes
				SET note_text = NULL, redacted = TRUE
				WHERE patient_id = $1
			`, ev.PatientID); err != nil {
				return err
			}

			if _, err := tx.Exec(txCtx, `
				UPDATE consultations.consultation_outcomes
				SET outcome_summary = NULL, redacted = TRUE
				WHERE patient_id = $1
			`, ev.PatientID); err != nil {
				return err
			}

			if _, err := tx.Exec(txCtx, `
				UPDATE consultations.consultations
				SET outcome_summary = NULL, referral_notes = NULL
				WHERE patient_id = $1
			`, ev.PatientID); err != nil {
				return err
			}

			erased = true
			return nil
		})
		if err == nil && erased && s.invalidator != nil {
			s.invalidator.Invalidate()
		}
		return err
	})
}
