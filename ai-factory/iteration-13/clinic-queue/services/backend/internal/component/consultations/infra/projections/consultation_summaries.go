package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v1"
	eventsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/domain/events/v2"
	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/persistence"
)

// ConsultationSummaries maintains the inline consultations.consultation_summaries read model.
type ConsultationSummaries struct {
	codec    *persistence.EventCodec
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

var _ cqrspostgres.Projection = (*ConsultationSummaries)(nil)

// NewConsultationSummaries constructs the consultation_summaries inline projection.
func NewConsultationSummaries(
	codec *persistence.EventCodec,
	env *envelope.Envelope,
	keyStore *encpostgres.Store,
) *ConsultationSummaries {
	return &ConsultationSummaries{codec: codec, env: env, keyStore: keyStore}
}

// Handle applies Consultation and PatientDataErased events inline within the write transaction.
func (p *ConsultationSummaries) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches cqrspostgres.Projection
	ev, err := p.codec.DecodeSingle(ctx, tx, pe)
	if err != nil {
		return err
	}
	switch e := ev.(type) {
	case eventsv1.ConsultationOpened:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultations.consultation_summaries (
				consultation_id, queue_id, entry_id, patient_id, ticket_number, room_code, status, opened_at, stream_version
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			ON CONFLICT (consultation_id) DO NOTHING
		`, e.ConsultationID, e.QueueID, e.EntryID, e.PatientID, e.TicketNumber, e.RoomCode, domain.StatusPending, e.OpenedAt.UTC(), pe.StreamVersion)
	case eventsv2.ConsultationOpened:
		_, err = tx.Exec(ctx, `
			INSERT INTO consultations.consultation_summaries (
				consultation_id, queue_id, entry_id, patient_id, ticket_number, room_code, triage_priority, status, opened_at, stream_version
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT (consultation_id) DO NOTHING
		`, e.ConsultationID, e.QueueID, e.EntryID, e.PatientID, e.TicketNumber, e.RoomCode, e.TriagePriority, domain.StatusPending, e.OpenedAt.UTC(), pe.StreamVersion)
	case eventsv1.ConsultationStarted:
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultation_summaries
			SET clinician_id = $2, status = $3, started_at = $4, stream_version = $5
			WHERE consultation_id = $1 AND stream_version < $5
		`, e.ConsultationID, e.ClinicianID, domain.StatusInProgress, e.StartedAt.UTC(), pe.StreamVersion)
	case eventsv1.ConsultationNotesRecorded:
		return p.onNotesRecorded(ctx, tx, e, pe.StreamVersion)
	case eventsv1.ConsultationCompleted:
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultation_summaries
			SET status = $2, outcome_code = $3, completed_at = $4, stream_version = $5
			WHERE consultation_id = $1 AND stream_version < $5
		`, e.ConsultationID, domain.StatusCompleted, e.OutcomeCode, e.CompletedAt.UTC(), pe.StreamVersion)
	case eventsv2.ConsultationCompleted:
		return p.onCompletedV2(ctx, tx, e, pe.StreamVersion)
	case eventsv1.ConsultationAborted:
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultation_summaries
			SET status = $2, aborted_at = $3, stream_version = $4
			WHERE consultation_id = $1 AND stream_version < $4
		`, e.ConsultationID, domain.StatusAborted, e.AbortedAt.UTC(), pe.StreamVersion)
	case eventsv1.PatientDataErased:
		_, err = tx.Exec(ctx, `
			UPDATE consultations.consultation_summaries
			SET clinical_notes_ct = NULL,
			    outcome_summary_ct = NULL,
			    referral_notes_ct = NULL,
			    patient_erased = TRUE,
			    patient_record_version = $2
			WHERE patient_id = $1 AND patient_record_version < $2
		`, e.PatientID, pe.StreamVersion)
	default:
		return nil
	}
	if err != nil {
		return fmt.Errorf("project consultation_summaries %s: %w", pe.EventType, err)
	}
	return nil
}

func (p *ConsultationSummaries) onCompletedV2(ctx context.Context, tx pgx.Tx, e eventsv2.ConsultationCompleted, version int64) error {
	var refNotesCT []byte
	if e.ReferralNotes != nil && *e.ReferralNotes != "" {
		key, err := p.keyStore.GetActiveKey(ctx, tx, concrypto.ScopePatientData, e.PatientID)
		if err != nil {
			return fmt.Errorf("get active key for referral_notes projection: %w", err)
		}
		aad, err := messaging.BuildAAD(e.PatientID, "consultation_summaries.referral_notes", persistence.SchemaName)
		if err != nil {
			return err
		}
		ct, err := p.env.Encrypt(ctx, key, []byte(*e.ReferralNotes), aad)
		if err != nil {
			return fmt.Errorf("encrypt referral_notes for projection: %w", err)
		}
		refNotesCT = ct
	}
	_, err := tx.Exec(ctx, `
		UPDATE consultations.consultation_summaries
		SET status = $2,
		    outcome_code = $3,
		    referral_specialty = $4,
		    referral_notes_ct = $5,
		    completed_at = $6,
		    stream_version = $7
		WHERE consultation_id = $1 AND stream_version < $7
	`, e.ConsultationID, domain.StatusCompleted, e.OutcomeCode, e.ReferralSpecialty, refNotesCT, e.CompletedAt.UTC(), version)
	if err != nil {
		return fmt.Errorf("update consultation_summaries completed v2: %w", err)
	}
	return nil
}

func (p *ConsultationSummaries) onNotesRecorded(ctx context.Context, tx pgx.Tx, e eventsv1.ConsultationNotesRecorded, version int64) error {
	sessions := concrypto.NewSessionCache(p.env)
	defer sessions.Close()
	deps := concrypto.CodecDeps{DBTX: tx, KeyStore: p.keyStore, Sessions: sessions}

	notesAAD, err := messaging.BuildAAD(e.PatientID, "consultation_summaries.clinical_notes", persistence.SchemaName)
	if err != nil {
		return err
	}
	notesCT, err := concrypto.EncryptString(ctx, deps, e.PatientID, e.ClinicalNotes, notesAAD)
	if err != nil {
		return err
	}
	var summaryCT *string
	if e.OutcomeSummary != nil && *e.OutcomeSummary != "" {
		sumAAD, err := messaging.BuildAAD(e.PatientID, "consultation_summaries.outcome_summary", persistence.SchemaName)
		if err != nil {
			return err
		}
		ct, err := concrypto.EncryptString(ctx, deps, e.PatientID, *e.OutcomeSummary, sumAAD)
		if err != nil {
			return err
		}
		summaryCT = &ct
	}
	_, err = tx.Exec(ctx, `
		UPDATE consultations.consultation_summaries
		SET clinical_notes_ct = $2,
		    outcome_code = COALESCE($3, outcome_code),
		    outcome_summary_ct = COALESCE($4, outcome_summary_ct),
		    stream_version = $5
		WHERE consultation_id = $1 AND stream_version < $5
	`, e.ConsultationID, notesCT, e.OutcomeCode, summaryCT, version)
	if err != nil {
		return fmt.Errorf("update consultation_summaries notes: %w", err)
	}
	return nil
}
