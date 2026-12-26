package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
)

// ConsultationsSummaryProjection maintains consultations.consultations_summary inline in the write transaction.
type ConsultationsSummaryProjection struct {
	codec  *persistence.EventCodec
	crypto *persistence.Crypto
}

// NewConsultationsSummaryProjection constructs ConsultationsSummaryProjection.
func NewConsultationsSummaryProjection(codec *persistence.EventCodec, crypto *persistence.Crypto) *ConsultationsSummaryProjection {
	return &ConsultationsSummaryProjection{codec: codec, crypto: crypto}
}

// Name returns the projection name used by choreography tracing.
func (p *ConsultationsSummaryProjection) Name() string { return "consultations_summary" }

// Handle applies consultation lifecycle events to consultations.consultations_summary.
func (p *ConsultationsSummaryProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	switch pe.EventType {
	case "ConsultationPrepared", "ConsultationStarted", "ConsultationNotesRecorded", "ConsultationCompleted", "ConsultationPatientDataErased":
	default:
		return nil
	}
	ev, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return fmt.Errorf("consultations_summary projection decode: %w", err)
	}
	switch e := ev.(type) {
	case eventsv1.ConsultationPrepared:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultations.consultations_summary (
				consultation_id, entry_id, patient_id, room, status, version, prepared_at
			) VALUES ($1, $2, $3, $4, 'prepared', $5, $6)
			ON CONFLICT (consultation_id) DO UPDATE SET
				room = EXCLUDED.room,
				version = EXCLUDED.version
			WHERE consultations.consultations_summary.version < EXCLUDED.version
		`, e.ConsultationID, e.EntryID, e.PatientID, e.Room, pe.StreamVersion, e.PreparedAt)
		return err

	case eventsv1.ConsultationStarted:
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultations_summary
			SET status = 'in_progress', clinician_id = $2, started_at = $3, version = $4
			WHERE consultation_id = $1 AND version < $4
		`, e.ConsultationID, e.ClinicianID, e.StartedAt, pe.StreamVersion)
		return err

	case eventsv1.ConsultationNotesRecorded:
		sessions := persistence.NewSessionCache(p.crypto.KeyStore, p.crypto.Env)
		defer sessions.Close()
		notesEnc, err := p.crypto.EncryptBytes(ctx, tx, sessions, e.PatientID.String(), "notes", e.Notes)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultations_summary
			SET notes_enc = $2,
				outcome = CASE WHEN $3 <> '' THEN $3 ELSE outcome END,
				version = $4
			WHERE consultation_id = $1 AND version < $4
		`, e.ConsultationID, notesEnc, e.Outcome, pe.StreamVersion)
		return err

	case eventsv1.ConsultationCompleted:
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultations_summary
			SET status = 'completed', outcome = $2, completed_at = $3, version = $4
			WHERE consultation_id = $1 AND version < $4
		`, e.ConsultationID, e.Outcome, e.CompletedAt, pe.StreamVersion)
		return err

	case eventsv1.ConsultationPatientDataErased:
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultations_summary
			SET notes_enc = NULL,
				patient_data_erased = TRUE,
				erased_at = $2,
				version = $3
			WHERE consultation_id = $1 AND version < $3
		`, e.ConsultationID, e.ErasedAt, pe.StreamVersion)
		return err
	}
	return nil
}

var _ cqrspostgres.Projection = (*ConsultationsSummaryProjection)(nil)
