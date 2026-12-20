package projections

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
)

type TriageQueueProjection struct {
	keyStore *encpostgres.Store
	scope    string
}

func NewTriageQueueProjection(keyStore *encpostgres.Store, scope string) *TriageQueueProjection {
	return &TriageQueueProjection{
		keyStore: keyStore,
		scope:    scope,
	}
}

func (p *TriageQueueProjection) Name() string {
	return "triage_queue"
}

type patientCheckedInWire struct {
	TicketID    string    `json:"ticket_id"`
	PatientID   string    `json:"patient_id"`
	PatientName string    `json:"patient_name"`
	Complaint   string    `json:"complaint"`
	CheckedInAt time.Time `json:"checked_in_at"`
}

type patientTriagedWire struct {
	TicketID       string    `json:"ticket_id"`
	PatientID      string    `json:"patient_id"`
	Priority       string    `json:"priority"`
	HeartRateBPM   int64     `json:"heart_rate_bpm"`
	TemperatureC10 int64     `json:"temperature_c10"`
	AssessedBy     string    `json:"assessed_by"`
	AssessedAt     time.Time `json:"assessed_at"`
}

type patientContactErasedWire struct {
	TicketID  string    `json:"ticket_id"`
	PatientID string    `json:"patient_id"`
	ErasedAt  time.Time `json:"erased_at"`
}

func (p *TriageQueueProjection) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "PatientCheckedIn":
		return p.handleCheckedIn(ctx, tx, event)
	case "PatientTriaged":
		return p.handleTriaged(ctx, tx, event)
	case "PatientContactErased":
		return p.handleContactErased(ctx, tx, event)
	default:
		return nil
	}
}

func (p *TriageQueueProjection) handleCheckedIn(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var wire patientCheckedInWire
	if err := json.Unmarshal(event.Payload, &wire); err != nil {
		return fmt.Errorf("decode PatientCheckedIn for triage_queue: %w", err)
	}

	const query = `
		INSERT INTO triage_queue (
			ticket_id, patient_id, patient_name, complaint, checked_in_at, status, version
		) VALUES ($1, $2, $3, $4, $5, 'checked_in', $6)
		ON CONFLICT (ticket_id) DO UPDATE SET
			patient_id = EXCLUDED.patient_id,
			patient_name = EXCLUDED.patient_name,
			complaint = EXCLUDED.complaint,
			checked_in_at = EXCLUDED.checked_in_at,
			status = EXCLUDED.status,
			version = EXCLUDED.version
		WHERE triage_queue.version < $6
	`
	_, err := tx.Exec(ctx, query,
		wire.TicketID,
		wire.PatientID,
		wire.PatientName,
		wire.Complaint,
		wire.CheckedInAt,
		event.StreamVersion,
	)
	if err != nil {
		return fmt.Errorf("upsert triage_queue on checked in: %w", err)
	}
	return nil
}

func (p *TriageQueueProjection) handleTriaged(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var wire patientTriagedWire
	if err := json.Unmarshal(event.Payload, &wire); err != nil {
		return fmt.Errorf("decode PatientTriaged for triage_queue: %w", err)
	}

	const query = `
		UPDATE triage_queue SET
			status = 'triaged',
			priority = $2,
			heart_rate_bpm = $3,
			temperature_c10 = $4,
			assessed_by = $5,
			assessed_at = $6,
			version = $7
		WHERE ticket_id = $1 AND triage_queue.version < $7
	`
	_, err := tx.Exec(ctx, query,
		wire.TicketID,
		wire.Priority,
		wire.HeartRateBPM,
		wire.TemperatureC10,
		wire.AssessedBy,
		wire.AssessedAt,
		event.StreamVersion,
	)
	if err != nil {
		return fmt.Errorf("update triage_queue on triaged: %w", err)
	}
	return nil
}

func (p *TriageQueueProjection) handleContactErased(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	var wire patientContactErasedWire
	if err := json.Unmarshal(event.Payload, &wire); err != nil {
		return fmt.Errorf("decode PatientContactErased for triage_queue: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO triage_erased_patients (patient_id, erased_at)
		VALUES ($1, $2)
		ON CONFLICT (patient_id) DO NOTHING
	`, wire.PatientID, wire.ErasedAt); err != nil {
		return fmt.Errorf("record triage erasure tombstone: %w", err)
	}

	if err := p.keyStore.DestroyKeys(ctx, tx, p.scope, wire.PatientID); err != nil {
		return fmt.Errorf("destroy patient contact keys: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE triage_queue SET
			contact_erased = TRUE,
			version = $2
		WHERE ticket_id = $1 AND triage_queue.version < $2
	`, wire.TicketID, event.StreamVersion); err != nil {
		return fmt.Errorf("mark triage_queue contact erased: %w", err)
	}
	return nil
}
