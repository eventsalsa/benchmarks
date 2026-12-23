package projections

import (
	"context"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
)

type ConsultationPatientDirectoryProjection struct {
	codec *conspersistence.RedactedCodec
}

func NewConsultationPatientDirectoryProjection(codec *conspersistence.RedactedCodec) *ConsultationPatientDirectoryProjection {
	return &ConsultationPatientDirectoryProjection{codec: codec}
}

func (p *ConsultationPatientDirectoryProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.DecodeOne(ctx, pe)
	if err != nil {
		return err
	}
	switch ev := decoded.(type) {
	case eventsv1.ConsultationPatientRegistered:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultation.consultation_patient_directory (patient_id, status, version)
			VALUES ($1, 'registered', $2)
			ON CONFLICT (patient_id) DO UPDATE
			SET status = 'registered', version = EXCLUDED.version
			WHERE consultation.consultation_patient_directory.version < EXCLUDED.version`,
			ev.PatientID, pe.StreamVersion)
		return err
	case eventsv1.ConsultationPatientErased:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultation.consultation_patient_directory (patient_id, status, version)
			VALUES ($1, 'erased', $2)
			ON CONFLICT (patient_id) DO UPDATE
			SET status = 'erased', version = EXCLUDED.version
			WHERE consultation.consultation_patient_directory.version < EXCLUDED.version`,
			ev.PatientID, pe.StreamVersion)
		return err
	default:
		return nil
	}
}

var _ postgres.Projection = (*ConsultationPatientDirectoryProjection)(nil)
