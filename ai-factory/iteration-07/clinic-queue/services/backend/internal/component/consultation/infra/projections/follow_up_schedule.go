package projections

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
)

// FollowUpSchedule is a non-decrypting inline read model for follow-up scheduling.
type FollowUpSchedule struct{}

var _ cqrspostgres.Projection = (*FollowUpSchedule)(nil)

func NewFollowUpSchedule() *FollowUpSchedule { return &FollowUpSchedule{} }

func (p *FollowUpSchedule) Name() string { return "follow_up_schedule" }

type followUpScheduledWire struct {
	FollowUpID     string          `json:"follow_up_id"`
	ConsultationID string          `json:"consultation_id"`
	PatientID      string          `json:"patient_id"`
	ScheduledFor   string          `json:"scheduled_for"`
	Instructions   json.RawMessage `json:"instructions"`
	ScheduledAt    string          `json:"scheduled_at"`
}

type followUpCancelledWire struct {
	FollowUpID  string `json:"follow_up_id"`
	ReasonCode  string `json:"reason_code"`
	CancelledAt string `json:"cancelled_at"`
}

func (p *FollowUpSchedule) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "FollowUpScheduled":
		var wire followUpScheduledWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO consultation.follow_up_schedule (
				follow_up_id, consultation_id, patient_id, scheduled_for,
				instructions_ciphertext, status, reason_code, version, updated_at
			) VALUES ($1, $2, $3, $4, $5, 'scheduled', '', $6, $7)
			ON CONFLICT (follow_up_id) DO UPDATE SET
				consultation_id = EXCLUDED.consultation_id,
				patient_id = EXCLUDED.patient_id,
				scheduled_for = EXCLUDED.scheduled_for,
				instructions_ciphertext = EXCLUDED.instructions_ciphertext,
				status = 'scheduled',
				reason_code = '',
				version = EXCLUDED.version,
				updated_at = EXCLUDED.updated_at
			WHERE consultation.follow_up_schedule.version < $6`,
			wire.FollowUpID,
			wire.ConsultationID,
			wire.PatientID,
			wire.ScheduledFor,
			string(wire.Instructions),
			event.StreamVersion,
			wire.ScheduledAt,
		)
		return err
	case "FollowUpCancelled":
		var wire followUpCancelledWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE consultation.follow_up_schedule
			SET status = 'cancelled',
				reason_code = $2,
				version = $3,
				updated_at = $4
			WHERE follow_up_id = $1 AND version < $3`,
			wire.FollowUpID,
			wire.ReasonCode,
			event.StreamVersion,
			wire.CancelledAt,
		)
		return err
	default:
		return nil
	}
}
