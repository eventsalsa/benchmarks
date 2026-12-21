// Package projections implements consultation's inline read-model projections.
package projections

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "clinicqueue/internal/component/consultation/domain/events/v1"
	"clinicqueue/internal/component/consultation/infra/persistence"
)

// ConsultationSummariesProjection maintains consultation.consultations
// synchronously inside consultation command transactions.
type ConsultationSummariesProjection struct {
	codec *persistence.EventCodec
	keys  *encryptionpostgres.Store
	env   *envelope.Envelope
}

// NewConsultationSummariesProjection constructs the consultation_summaries projection.
func NewConsultationSummariesProjection(
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
) *ConsultationSummariesProjection {
	if keys == nil || env == nil {
		panic("consultation projections: keys and envelope are required")
	}
	codec, err := persistence.NewEventCodec(persistence.CodecDeps{Keys: keys, Env: env})
	if err != nil {
		panic(fmt.Sprintf("consultation projections: event codec: %v", err))
	}
	return &ConsultationSummariesProjection{codec: codec, keys: keys, env: env}
}

// Name returns the read-model name used by tracing decorators.
func (p *ConsultationSummariesProjection) Name() string { return "consultation_summaries" }

// Handle applies ConsultationOpened and ClinicalNotesRecorded idempotently.
func (p *ConsultationSummariesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	switch pe.EventType {
	case "ConsultationOpened":
		return p.handleOpened(ctx, tx, pe)
	case "ClinicalNotesRecorded":
		return p.handleNotesRecorded(ctx, tx, pe)
	default:
		return nil
	}
}

func (p *ConsultationSummariesProjection) handleOpened(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	var ev eventsv1.ConsultationOpened
	if err := json.Unmarshal(pe.Payload, &ev); err != nil {
		return fmt.Errorf("consultation projections: decode ConsultationOpened: %w", err)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO consultation.consultations (
			consultation_id, visit_id, patient_id, clinic_id, room, status,
			notes_enc, notes_key_version, version, opened_at, notes_recorded_at
		)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, 'opened', NULL, NULL, $6, $7, NULL)
		ON CONFLICT (consultation_id) DO UPDATE SET
			visit_id = EXCLUDED.visit_id,
			patient_id = EXCLUDED.patient_id,
			clinic_id = EXCLUDED.clinic_id,
			room = EXCLUDED.room,
			status = EXCLUDED.status,
			version = EXCLUDED.version,
			opened_at = EXCLUDED.opened_at
		WHERE consultation.consultations.version < EXCLUDED.version
	`,
		ev.ConsultationID,
		ev.VisitID,
		ev.PatientID,
		ev.ClinicID,
		ev.Room,
		pe.StreamVersion,
		ev.OpenedAt,
	)
	return err
}

func (p *ConsultationSummariesProjection) handleNotesRecorded(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
) error {
	decoded, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return err
	}
	ev, ok := decoded.(eventsv1.ClinicalNotesRecorded)
	if !ok {
		return fmt.Errorf("consultation projections: unexpected event type %T", decoded)
	}
	sessions := persistence.NewSessionCache()
	defer sessions.Close()
	notesEnc, keyVersion, err := persistence.EncryptStringWithActiveKey(
		ctx,
		tx,
		p.keys,
		p.env,
		sessions,
		persistence.PatientScope,
		ev.PatientID,
		ev.Notes,
	)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE consultation.consultations
		SET status = 'notes_recorded',
			notes_enc = $2,
			notes_key_version = $3,
			version = $4,
			notes_recorded_at = $5
		WHERE consultation_id = $1::uuid
			AND version < $4
	`,
		ev.ConsultationID,
		[]byte(notesEnc),
		keyVersion,
		pe.StreamVersion,
		ev.RecordedAt,
	)
	return err
}
