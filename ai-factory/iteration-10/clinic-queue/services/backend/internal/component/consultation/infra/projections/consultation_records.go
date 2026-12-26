package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/clinic-queue/backend/internal/component/consultation/domain"
	v1 "github.com/clinic-queue/backend/internal/component/consultation/domain/events/v1"
	"github.com/clinic-queue/backend/internal/component/consultation/infra/persistence"
)

// ConsultationRecordsProjection updates consultation.consultation_records inline inside the write tx.
func ConsultationRecordsProjection(crypto *persistence.CryptoDeps, fc *persistence.Codec[*persistence.SessionCache]) cqrspostgres.Projection {
	return cqrspostgres.ProjectionFunc(func(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
		if pe.StreamType != persistence.StreamTypeConsultation {
			return nil
		}
		sc := crypto.NewSessionCache(tx)
		defer sc.Close()

		ev, err := fc.Decode(ctx, sc, pe)
		if err != nil {
			return fmt.Errorf("consultation_records: decode %s: %w", pe.EventType, err)
		}

		switch e := ev.(type) {
		case v1.ConsultationOpened:
			triageEnc, _, err := sc.EncryptBytes(ctx, persistence.KeyScopePatient, e.PatientID.String(), "cr.triage_reason", []byte(e.TriageReason))
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO consultation.consultation_records (
					consultation_id, entry_id, patient_id, room, triage_reason_enc,
					status, opened_at, version
				) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
				ON CONFLICT (consultation_id) DO UPDATE SET
					triage_reason_enc = EXCLUDED.triage_reason_enc,
					version = EXCLUDED.version
				WHERE consultation.consultation_records.version < EXCLUDED.version
			`, e.ConsultationID.String(), e.EntryID.String(), e.PatientID.String(), e.Room, triageEnc, string(domain.ConsultationStatusOpen), e.OpenedAt, pe.StreamVersion)
			return err

		case v1.ConsultationRecorded:
			pid := e.PatientID.String()
			notesEnc, _, err := sc.EncryptBytes(ctx, persistence.KeyScopePatient, pid, "cr.clinical_notes", []byte(e.ClinicalNotes))
			if err != nil {
				return err
			}
			diagEnc, _, err := sc.EncryptBytes(ctx, persistence.KeyScopePatient, pid, "cr.diagnosis_summary", []byte(e.DiagnosisSummary))
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				UPDATE consultation.consultation_records
				SET clinician_id = $2,
					clinical_notes_enc = $3,
					diagnosis_summary_enc = $4,
					status = $5,
					recorded_at = $6,
					version = $7
				WHERE consultation_id = $1 AND version < $7
			`, e.ConsultationID.String(), e.ClinicianID, notesEnc, diagEnc, string(domain.ConsultationStatusRecorded), e.RecordedAt, pe.StreamVersion)
			return err

		case v1.ConsultationDataErased:
			_, err = tx.Exec(ctx, `
				UPDATE consultation.consultation_records
				SET triage_reason_enc = NULL,
					clinical_notes_enc = NULL,
					diagnosis_summary_enc = NULL,
					status = $2,
					erased_at = $3,
					version = $4
				WHERE consultation_id = $1 AND version < $4
			`, e.ConsultationID.String(), string(domain.ConsultationStatusErased), e.ErasedAt, pe.StreamVersion)
			return err
		}
		return nil
	})
}
