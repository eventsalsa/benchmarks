package projections

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/snapshot"
	"eventsalsa.dev/store"
)

type ConsultationSummaries struct {
	snapshotStore snapshot.Store
	streamType    string
}

var _ cqrspostgres.Projection = (*ConsultationSummaries)(nil)

func NewConsultationSummaries(snapshotStore snapshot.Store, streamType string) *ConsultationSummaries {
	return &ConsultationSummaries{snapshotStore: snapshotStore, streamType: streamType}
}

func (p *ConsultationSummaries) Name() string { return "consultation_summaries" }

type openedWire struct {
	ConsultationID string `json:"consultation_id"`
	EntryID        string `json:"entry_id"`
	PatientID      string `json:"patient_id"`
	Room           string `json:"room"`
	OpenedAt       string `json:"opened_at"`
}

type startedWire struct {
	ConsultationID string          `json:"consultation_id"`
	ClinicianID    string          `json:"clinician_id"`
	BillingRef     json.RawMessage `json:"billing_ref"`
	StartedAt      string          `json:"started_at"`
}

type noteWire struct {
	ConsultationID string `json:"consultation_id"`
}

type completedWire struct {
	ConsultationID string `json:"consultation_id"`
	Outcome        string `json:"outcome"`
	CompletedAt    string `json:"completed_at"`
}

type erasedWire struct {
	ConsultationID string `json:"consultation_id"`
	ErasedAt       string `json:"erased_at"`
}

func (p *ConsultationSummaries) Handle(ctx context.Context, tx pgx.Tx, event store.PersistedEvent) error {
	switch event.EventType {
	case "ConsultationOpened":
		var wire openedWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO consultation.consultation_summaries (
				consultation_id, entry_id, patient_id, room, status, opened_at, stream_version
			) VALUES ($1, $2, $3, $4, 'opened', $5, $6)
			ON CONFLICT (consultation_id) DO UPDATE SET
				entry_id = EXCLUDED.entry_id,
				patient_id = EXCLUDED.patient_id,
				room = EXCLUDED.room,
				status = 'opened',
				opened_at = EXCLUDED.opened_at,
				stream_version = EXCLUDED.stream_version
			WHERE EXCLUDED.stream_version > consultation.consultation_summaries.stream_version
			  AND consultation.consultation_summaries.status <> 'redacted'`,
			wire.ConsultationID, wire.EntryID, wire.PatientID, wire.Room, wire.OpenedAt, event.StreamVersion)
		return err
	case "ConsultationStarted":
		var wire startedWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE consultation.consultation_summaries
			SET clinician_id = $2,
				billing_ref_ciphertext = $3,
				started_at = $4,
				status = 'started',
				stream_version = $5
			WHERE consultation_id = $1 AND stream_version < $5 AND status <> 'redacted'`,
			wire.ConsultationID, wire.ClinicianID, string(wire.BillingRef), wire.StartedAt, event.StreamVersion)
		return err
	case "ClinicalNoteRecorded":
		var wire noteWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE consultation.consultation_summaries
			SET note_count = note_count + 1,
				stream_version = $2
			WHERE consultation_id = $1 AND stream_version < $2 AND status <> 'redacted'`,
			wire.ConsultationID, event.StreamVersion)
		return err
	case "ConsultationCompleted":
		var wire completedWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE consultation.consultation_summaries
			SET outcome = $2,
				completed_at = $3,
				status = 'completed',
				stream_version = $4
			WHERE consultation_id = $1 AND stream_version < $4 AND status <> 'redacted'`,
			wire.ConsultationID, wire.Outcome, wire.CompletedAt, event.StreamVersion)
		return err
	case "ConsultationPatientErased":
		var wire erasedWire
		if err := json.Unmarshal(event.Payload, &wire); err != nil {
			return err
		}
		if err := p.snapshotStore.Delete(ctx, tx, p.streamType, wire.ConsultationID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			UPDATE consultation.consultation_summaries
			SET redacted = TRUE,
				status = 'redacted',
				billing_ref_ciphertext = '',
				erased_at = $2,
				stream_version = $3
			WHERE consultation_id = $1 AND stream_version < $3`,
			wire.ConsultationID, wire.ErasedAt, event.StreamVersion)
		return err
	default:
		return nil
	}
}
