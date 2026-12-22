package persistence

import (
	"context"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// ConsultationProjection updates the consultation directory read model inline.
type ConsultationProjection struct {
	keys *Keys
}

// NewConsultationProjection constructs the consultation read-model projection.
func NewConsultationProjection(keys *Keys) *ConsultationProjection {
	return &ConsultationProjection{keys: keys}
}

// Handle applies one consultation-stream event inside the write transaction.
func (p *ConsultationProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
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
	case v1.ConsultationStarted:
		return p.onStarted(ctx, tx, pe, ev)
	case v1.ClinicalNoteRecorded:
		return p.onNoteRecorded(ctx, tx, pe, ev)
	case v1.ConsultationCompleted:
		return p.onCompleted(ctx, tx, pe, ev)
	case v1.PatientRecordsErased:
		return p.onPatientRecordsErased(ctx, tx, ev)
	default:
		return nil
	}
}

func (p *ConsultationProjection) onStarted(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.ConsultationStarted,
) error {
	sessions := NewSessionCache(p.keys.Envelope)
	defer sessions.Close()
	displayName, err := p.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, ev.PatientID, "read_patient_display_name", ev.PatientDisplayName)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
INSERT INTO consultation.consultations (consultation_id, patient_id, room, patient_display_name_cipher, notes_cipher, completed, erased, version, updated_at)
VALUES ($1, $2, $3, $4, '[]'::jsonb, FALSE, FALSE, $5, NOW())
ON CONFLICT (consultation_id) DO UPDATE SET
    patient_id = EXCLUDED.patient_id,
    room = EXCLUDED.room,
    patient_display_name_cipher = EXCLUDED.patient_display_name_cipher,
    notes_cipher = EXCLUDED.notes_cipher,
    completed = FALSE,
    erased = FALSE,
    version = EXCLUDED.version,
    updated_at = NOW()
WHERE consultations.version < EXCLUDED.version`,
		ev.ConsultationID, ev.PatientID, ev.Room, displayName, pe.StreamVersion,
	)
	return err
}

func (p *ConsultationProjection) onNoteRecorded(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.ClinicalNoteRecorded,
) error {
	sessions := NewSessionCache(p.keys.Envelope)
	defer sessions.Close()
	note, err := p.keys.EncodeField(ctx, tx, sessions, PatientKeyScope, ev.PatientID, "read_note_text", ev.NoteText)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
UPDATE consultation.consultations
SET notes_cipher = notes_cipher || jsonb_build_array($2::text), version = $3, updated_at = NOW()
WHERE consultation_id = $1 AND version < $3`,
		ev.ConsultationID, note, pe.StreamVersion,
	)
	return err
}

func (p *ConsultationProjection) onCompleted(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
	ev v1.ConsultationCompleted,
) error {
	_, err := tx.Exec(ctx, `
UPDATE consultation.consultations
SET completed = TRUE, version = $2, updated_at = NOW()
WHERE consultation_id = $1 AND version < $2`,
		ev.ConsultationID, pe.StreamVersion,
	)
	return err
}

func (p *ConsultationProjection) onPatientRecordsErased(
	ctx context.Context,
	tx pgx.Tx,
	ev v1.PatientRecordsErased,
) error {
	_, err := tx.Exec(ctx, `
UPDATE consultation.consultations
SET patient_display_name_cipher = '', notes_cipher = '[]'::jsonb, erased = TRUE, updated_at = NOW()
WHERE patient_id = $1`,
		ev.PatientID,
	)
	return err
}

var _ eventsalsaenc.Projection = (*ConsultationProjection)(nil)
