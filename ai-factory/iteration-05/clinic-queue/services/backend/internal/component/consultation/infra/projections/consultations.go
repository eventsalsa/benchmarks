package projections

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/store"
)

type ConsultationsProjection struct{}

func NewConsultationsProjection() *ConsultationsProjection {
	return &ConsultationsProjection{}
}

func (p *ConsultationsProjection) Name() string {
	return "consultations"
}

type consultationStartedWire struct {
	ConsultationID string    `json:"consultation_id"`
	TicketID       string    `json:"ticket_id"`
	PatientID      string    `json:"patient_id"`
	Priority       string    `json:"priority"`
	StartedAt      time.Time `json:"started_at"`
}

type consultationHandedOverWire struct {
	ConsultationID  string    `json:"consultation_id"`
	FromPhysicianID string    `json:"from_physician_id"`
	ToPhysicianID   string    `json:"to_physician_id"`
	Reason          string    `json:"reason"`
	HandedOverAt    time.Time `json:"handed_over_at"`
}

type consultationCompletedWire struct {
	ConsultationID string    `json:"consultation_id"`
	PhysicianID    string    `json:"physician_id"`
	Disposition    string    `json:"disposition"`
	CompletedAt    time.Time `json:"completed_at"`
}

func (p *ConsultationsProjection) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "ConsultationStarted":
		return p.handleStarted(ctx, tx, event)
	case "ConsultationHandedOver":
		return p.handleHandedOver(ctx, tx, event)
	case "ConsultationCompleted":
		return p.handleCompleted(ctx, tx, event)
	default:
		return nil
	}
}

func (p *ConsultationsProjection) handleStarted(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var wire consultationStartedWire
	if err := json.Unmarshal(event.Payload, &wire); err != nil {
		return fmt.Errorf("decode ConsultationStarted for consultations: %w", err)
	}

	const query = `
		INSERT INTO consultations (
			consultation_id, ticket_id, patient_id, priority, started_at, status, version
		) VALUES ($1, $2, $3, $4, $5, 'started', $6)
		ON CONFLICT (consultation_id) DO UPDATE SET
			ticket_id = EXCLUDED.ticket_id,
			patient_id = EXCLUDED.patient_id,
			priority = EXCLUDED.priority,
			started_at = EXCLUDED.started_at,
			status = EXCLUDED.status,
			version = EXCLUDED.version
		WHERE consultations.version < $6
	`
	_, err := tx.Exec(ctx, query,
		wire.ConsultationID,
		wire.TicketID,
		wire.PatientID,
		wire.Priority,
		wire.StartedAt,
		event.StreamVersion,
	)
	if err != nil {
		return fmt.Errorf("upsert consultations on started: %w", err)
	}
	return nil
}

func (p *ConsultationsProjection) handleHandedOver(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var wire consultationHandedOverWire
	if err := json.Unmarshal(event.Payload, &wire); err != nil {
		return fmt.Errorf("decode ConsultationHandedOver for consultations: %w", err)
	}

	const query = `
		UPDATE consultations SET
			assigned_physician_id = $2,
			version = $3
		WHERE consultation_id = $1 AND consultations.version < $3
	`
	_, err := tx.Exec(ctx, query,
		wire.ConsultationID,
		wire.ToPhysicianID,
		event.StreamVersion,
	)
	if err != nil {
		return fmt.Errorf("update consultations on handed over: %w", err)
	}
	return nil
}

func (p *ConsultationsProjection) handleCompleted(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var wire consultationCompletedWire
	if err := json.Unmarshal(event.Payload, &wire); err != nil {
		return fmt.Errorf("decode ConsultationCompleted for consultations: %w", err)
	}

	const query = `
		UPDATE consultations SET
			status = 'completed',
			physician_id = $2,
			disposition = $3,
			completed_at = $4,
			version = $5
		WHERE consultation_id = $1 AND consultations.version < $5
	`
	_, err := tx.Exec(ctx, query,
		wire.ConsultationID,
		wire.PhysicianID,
		wire.Disposition,
		wire.CompletedAt,
		event.StreamVersion,
	)
	if err != nil {
		return fmt.Errorf("update consultations on completed: %w", err)
	}
	return nil
}
