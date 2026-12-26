package projections

import (
	"context"
	"fmt"

	snapshotpg "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
)

// ConsultationSummariesProjection maintains consultations.consultation_summaries inline within tx.
type ConsultationSummariesProjection struct {
	codec         *persistence.EventCodec
	snapshotStore *snapshotpg.Store
}

// NewConsultationSummariesProjection constructs a ConsultationSummariesProjection.
func NewConsultationSummariesProjection(codec *persistence.EventCodec, snapshotStore *snapshotpg.Store) *ConsultationSummariesProjection {
	return &ConsultationSummariesProjection{
		codec:         codec,
		snapshotStore: snapshotStore,
	}
}

// Name returns the projection name.
func (p *ConsultationSummariesProjection) Name() string {
	return "consultation_summaries"
}

// Handle processes Consultation events atomically inside tx.
func (p *ConsultationSummariesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.StreamType != domain.ConsultationStreamType {
		return nil
	}
	sessions := persistence.NewSessionCache(p.codec.KeyStore(), p.codec.Envelope())
	defer sessions.Close()
	dep := persistence.FieldDep{DB: tx, Sessions: sessions}

	decoded, err := p.codec.InnerCodec().Decode(ctx, dep, pe)
	if err != nil {
		return fmt.Errorf("decode consultation event %s: %w", pe.EventType, err)
	}

	switch ev := decoded.(type) {
	case eventsv1.ConsultationStarted:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultations.consultation_summaries (
				consultation_id, ticket_id, patient_id, clinician_id, status, started_at, version
			) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (consultation_id) DO NOTHING
		`, ev.ConsultationID.String(), ev.TicketID.String(), ev.PatientID.String(), ev.ClinicianID.String(), domain.ConsultationStatusInProgress, ev.StartedAt.UTC(), pe.StreamVersion)
		return err

	case eventsv1.ConsultationNotesRecorded:
		cid := ev.ConsultationID.String()
		pid := ev.PatientID.String()
		notesCT, err := persistence.EncryptRawString(ctx, dep, pid, ev.Notes, []byte("consultations:summary:"+cid+":notes"))
		if err != nil {
			return fmt.Errorf("encrypt summary notes: %w", err)
		}
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultation_summaries SET notes_ct = $2, version = $3
			WHERE consultation_id = $1 AND version < $3
		`, cid, notesCT, pe.StreamVersion)
		return err

	case eventsv1.ConsultationOutcomeRecorded:
		cid := ev.ConsultationID.String()
		pid := ev.PatientID.String()
		summaryCT, err := persistence.EncryptRawString(ctx, dep, pid, ev.Summary, []byte("consultations:summary:"+cid+":summary"))
		if err != nil {
			return fmt.Errorf("encrypt summary outcome: %w", err)
		}
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultation_summaries SET outcome_code = $2, summary_ct = $3, version = $4
			WHERE consultation_id = $1 AND version < $4
		`, cid, ev.OutcomeCode, summaryCT, pe.StreamVersion)
		return err

	case eventsv1.ConsultationCompleted:
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultation_summaries SET status = $2, completed_at = $3, version = $4
			WHERE consultation_id = $1 AND version < $4
		`, ev.ConsultationID.String(), domain.ConsultationStatusCompleted, ev.CompletedAt.UTC(), pe.StreamVersion)
		return err

	case eventsv1.ConsultationPatientDataErased:
		cid := ev.ConsultationID.String()
		if err := p.snapshotStore.Delete(ctx, tx, domain.ConsultationStreamType, cid); err != nil {
			return fmt.Errorf("delete consultation snapshot: %w", err)
		}
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultation_summaries SET
				notes_ct = NULL,
				summary_ct = NULL,
				patient_erased = TRUE,
				erased_at = $2,
				version = $3
			WHERE consultation_id = $1 AND version < $3
		`, cid, ev.ErasedAt.UTC(), pe.StreamVersion)
		return err

	default:
		return nil
	}
}
