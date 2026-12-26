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

// PatientConsultationIndexProjection tracks patient_id -> consultation_id for GDPR erasure fan-out.
type PatientConsultationIndexProjection struct {
	codec *persistence.EventCodec
}

// NewPatientConsultationIndexProjection constructs PatientConsultationIndexProjection.
func NewPatientConsultationIndexProjection(codec *persistence.EventCodec) *PatientConsultationIndexProjection {
	return &PatientConsultationIndexProjection{codec: codec}
}

// Name returns the projection name used by choreography tracing.
func (p *PatientConsultationIndexProjection) Name() string { return "patient_consultation_index" }

// Handle updates consultations.patient_consultation_index.
func (p *PatientConsultationIndexProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.EventType != "ConsultationPrepared" && pe.EventType != "ConsultationPatientDataErased" {
		return nil
	}
	ev, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return fmt.Errorf("patient_consultation_index decode: %w", err)
	}
	switch e := ev.(type) {
	case eventsv1.ConsultationPrepared:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultations.patient_consultation_index (patient_id, consultation_id, erased)
			VALUES ($1, $2, FALSE)
			ON CONFLICT (patient_id, consultation_id) DO NOTHING
		`, e.PatientID, e.ConsultationID)
		return err
	case eventsv1.ConsultationPatientDataErased:
		_, err = tx.Exec(ctx, `
			UPDATE consultations.patient_consultation_index
			SET erased = TRUE
			WHERE patient_id = $1 AND consultation_id = $2
		`, e.PatientID, e.ConsultationID)
		return err
	}
	return nil
}

var _ cqrspostgres.Projection = (*PatientConsultationIndexProjection)(nil)
