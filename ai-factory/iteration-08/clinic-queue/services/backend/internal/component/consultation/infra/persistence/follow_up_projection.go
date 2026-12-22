package persistence

import (
	"context"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// FollowUpProjection updates the consultation follow-up directory read model inline.
type FollowUpProjection struct {
	keys *Keys
}

// NewFollowUpProjection constructs the follow-up read-model projection.
func NewFollowUpProjection(keys *Keys) *FollowUpProjection {
	return &FollowUpProjection{keys: keys}
}

// Handle applies one follow-up or erasure event inside the write transaction.
func (p *FollowUpProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoder, err := NewEventDecoder(p.keys, tx)
	if err != nil {
		return err
	}
	defer decoder.Close()
	event, err := decoder.Decode(ctx, pe)
	if err != nil {
		return err
	}
	switch ev := event.(type) {
	case v1.FollowUpScheduled:
		return p.onScheduled(ctx, tx, pe, ev)
	case v1.PatientRecordsErased:
		return p.onPatientRecordsErased(ctx, tx, ev)
	default:
		return nil
	}
}

func (p *FollowUpProjection) onScheduled(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.FollowUpScheduled,
) error {
	sessions := NewSessionCache(p.keys.Envelope)
	defer sessions.Close()
	reason, err := p.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, ev.PatientID, "read_reason", ev.Reason)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO consultation.follow_ups (follow_up_id, patient_id, consultation_id, reason_cipher, scheduled_for, scheduled_at, status, version, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, 'scheduled', $7, NOW())
ON CONFLICT (follow_up_id) DO UPDATE SET
    patient_id = EXCLUDED.patient_id,
    consultation_id = EXCLUDED.consultation_id,
    reason_cipher = EXCLUDED.reason_cipher,
    scheduled_for = EXCLUDED.scheduled_for,
    scheduled_at = EXCLUDED.scheduled_at,
    status = 'scheduled',
    version = EXCLUDED.version,
    updated_at = NOW()
WHERE follow_ups.version < EXCLUDED.version`,
		ev.FollowUpID, ev.PatientID, ev.ConsultationID, reason, ev.ScheduledFor, ev.ScheduledAt, pe.StreamVersion,
	)
	return err
}

func (p *FollowUpProjection) onPatientRecordsErased(
	ctx context.Context,
	tx pgx.Tx,
	ev v1.PatientRecordsErased,
) error {
	_, err := tx.Exec(ctx, `
UPDATE consultation.follow_ups
SET reason_cipher = '', status = 'erased', updated_at = NOW()
WHERE patient_id = $1`,
		ev.PatientID,
	)
	return err
}

var _ eventsalsaenc.Projection = (*FollowUpProjection)(nil)
