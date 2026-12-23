package projections

import (
	"context"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "clinicqueue.dev/backend/internal/component/consultation/domain/events/v1"
	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
)

type FollowUpScheduleProjection struct {
	codec *conspersistence.RedactedCodec
}

func NewFollowUpScheduleProjection(codec *conspersistence.RedactedCodec) *FollowUpScheduleProjection {
	return &FollowUpScheduleProjection{codec: codec}
}

func (p *FollowUpScheduleProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.DecodeOne(ctx, pe)
	if err != nil {
		return err
	}
	switch ev := decoded.(type) {
	case eventsv1.FollowUpScheduled:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultation.follow_up_schedule
				(follow_up_id, patient_id, clinician_id, scheduled_for, scheduled_at, version)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (follow_up_id) DO UPDATE
			SET patient_id = EXCLUDED.patient_id, clinician_id = EXCLUDED.clinician_id,
				scheduled_for = EXCLUDED.scheduled_for, scheduled_at = EXCLUDED.scheduled_at,
				version = EXCLUDED.version
			WHERE consultation.follow_up_schedule.version < EXCLUDED.version`,
			ev.FollowUpID, ev.PatientID, ev.ClinicianID, ev.ScheduledFor, ev.ScheduledAt, pe.StreamVersion)
		return err
	case eventsv1.ConsultationPatientErased:
		_, err = tx.Exec(ctx, `
			DELETE FROM consultation.follow_up_schedule WHERE patient_id = $1`,
			ev.PatientID)
		return err
	default:
		return nil
	}
}

var _ postgres.Projection = (*FollowUpScheduleProjection)(nil)
