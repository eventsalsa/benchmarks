package projections

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/store"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
)

// QueueBoardProjection maintains reception.clinic_queue_entries synchronously
// inside the CheckInPatient and CallNextPatient write transactions.
type QueueBoardProjection struct{}

// NewQueueBoardProjection constructs the queue_board projection.
func NewQueueBoardProjection() *QueueBoardProjection {
	return &QueueBoardProjection{}
}

// Name returns the read-model name used by tracing decorators.
func (p *QueueBoardProjection) Name() string { return "queue_board" }

// Handle applies PatientCheckedIn and PatientCalled to the clinic queue board.
func (p *QueueBoardProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	switch pe.EventType {
	case "PatientCheckedIn":
		return p.handleCheckedIn(ctx, tx, pe)
	case "PatientCalled":
		return p.handleCalled(ctx, tx, pe)
	default:
		return nil
	}
}

func (p *QueueBoardProjection) handleCheckedIn(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	var ev eventsv1.PatientCheckedIn
	if err := json.Unmarshal(pe.Payload, &ev); err != nil {
		return fmt.Errorf("reception projections: decode PatientCheckedIn: %w", err)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO reception.clinic_queue_entries (
			clinic_id, visit_id, patient_id, status, room,
			position, version, checked_in_at, called_at
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, 'waiting', NULL, $4, $5, $6, NULL)
		ON CONFLICT (clinic_id, visit_id) DO UPDATE SET
			patient_id = EXCLUDED.patient_id,
			status = EXCLUDED.status,
			room = EXCLUDED.room,
			position = EXCLUDED.position,
			version = EXCLUDED.version,
			checked_in_at = EXCLUDED.checked_in_at,
			called_at = EXCLUDED.called_at
		WHERE reception.clinic_queue_entries.version < EXCLUDED.version
	`,
		ev.ClinicID,
		ev.VisitID,
		ev.PatientID,
		pe.StreamVersion,
		pe.StreamVersion,
		ev.CheckedInAt,
	)
	return err
}

func (p *QueueBoardProjection) handleCalled(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	var ev eventsv1.PatientCalled
	if err := json.Unmarshal(pe.Payload, &ev); err != nil {
		return fmt.Errorf("reception projections: decode PatientCalled: %w", err)
	}
	_, err := tx.Exec(ctx, `
		UPDATE reception.clinic_queue_entries
		SET status = 'called',
			room = $3,
			called_at = $4,
			version = $5
		WHERE clinic_id = $1::uuid
			AND visit_id = $2::uuid
			AND version < $5
	`,
		ev.ClinicID,
		ev.VisitID,
		ev.Room,
		ev.CalledAt,
		pe.StreamVersion,
	)
	return err
}
