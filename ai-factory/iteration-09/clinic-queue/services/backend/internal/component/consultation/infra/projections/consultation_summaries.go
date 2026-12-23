package projections

import (
	"context"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
)

type ConsultationSummariesProjection struct {
	codec *conspersistence.RedactedCodec
}

func NewConsultationSummariesProjection(codec *conspersistence.RedactedCodec) *ConsultationSummariesProjection {
	return &ConsultationSummariesProjection{codec: codec}
}

func (p *ConsultationSummariesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.DecodeOne(ctx, pe)
	if err != nil {
		return err
	}
	switch ev := decoded.(type) {
	case eventsv1.ConsultationRecorded:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultation.consultation_summaries
				(consultation_id, patient_id, clinician_id, recorded_at, version)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (consultation_id) DO UPDATE
			SET patient_id = EXCLUDED.patient_id, clinician_id = EXCLUDED.clinician_id,
				recorded_at = EXCLUDED.recorded_at, version = EXCLUDED.version
			WHERE consultation.consultation_summaries.version < EXCLUDED.version`,
			ev.ConsultationID, ev.PatientID, ev.ClinicianID, ev.RecordedAt, pe.StreamVersion)
		return err
	case eventsv1.ConsultationPatientErased:
		_, err = tx.Exec(ctx, `
			DELETE FROM consultation.consultation_summaries WHERE patient_id = $1`,
			ev.PatientID)
		return err
	default:
		return nil
	}
}

var _ postgres.Projection = (*ConsultationSummariesProjection)(nil)
