package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	concrypto "github.com/example/clinic-queue/services/backend/internal/component/consultations/infra/crypto"
)

type consultationSnapshotWire struct {
	ID                  string    `json:"id"`
	Exists              bool      `json:"exists"`
	QueueID             string    `json:"queue_id"`
	EntryID             string    `json:"entry_id"`
	PatientID           string    `json:"patient_id"`
	TicketNumber        string    `json:"ticket_number"`
	RoomCode            string    `json:"room_code"`
	TriagePriority      string    `json:"triage_priority,omitempty"`
	ClinicianID         string    `json:"clinician_id,omitempty"`
	Status              string    `json:"status"`
	OutcomeCode         string    `json:"outcome_code,omitempty"`
	ReferralSpecialty   string    `json:"referral_specialty,omitempty"`
	AbortReason         string    `json:"abort_reason,omitempty"`
	OpenedAt            time.Time `json:"opened_at"`
	StartedAt           time.Time `json:"started_at"`
	CompletedAt         time.Time `json:"completed_at"`
	AbortedAt           time.Time `json:"aborted_at"`
	NotesCipher         []byte    `json:"notes_cipher,omitempty"`
	ReferralNotesCipher []byte    `json:"referral_notes_cipher,omitempty"`
}

type consultationNotesPII struct {
	ClinicalNotes  string `json:"clinical_notes,omitempty"`
	OutcomeSummary string `json:"outcome_summary,omitempty"`
}

type consultationReferralNotesPII struct {
	ReferralNotes string `json:"referral_notes,omitempty"`
}

// NewConsultationSnapshotCodec returns a per-field wire DTO codec that compresses notes before encrypting under patient_id.
// Accepts both Release 1 (SchemaVersion 1) and Release 2 (SchemaVersion 2) snapshots seamlessly.
func NewConsultationSnapshotCodec(env *envelope.Envelope, keyStore *encpostgres.Store) snapshot.Codec[domain.Consultation] {
	return snapshot.FuncCodec(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, state domain.Consultation) ([]byte, error) {
			if meta.SchemaVersion != 1 && meta.SchemaVersion != SnapshotSchemaVersion {
				return nil, fmt.Errorf("unsupported consultation snapshot schema version: %d", meta.SchemaVersion)
			}
			wire := consultationSnapshotWire{
				ID:                state.ID,
				Exists:            state.Exists,
				QueueID:           state.QueueID,
				EntryID:           state.EntryID,
				PatientID:         state.PatientID,
				TicketNumber:      state.TicketNumber,
				RoomCode:          state.RoomCode,
				TriagePriority:    state.TriagePriority,
				ClinicianID:       state.ClinicianID,
				Status:            state.Status,
				OutcomeCode:       state.OutcomeCode,
				ReferralSpecialty: state.ReferralSpecialty,
				AbortReason:       state.AbortReason,
				OpenedAt:          state.OpenedAt,
				StartedAt:         state.StartedAt,
				CompletedAt:       state.CompletedAt,
				AbortedAt:         state.AbortedAt,
			}
			if state.ClinicalNotes != "" || state.OutcomeSummary != "" {
				notesBytes, err := json.Marshal(consultationNotesPII{
					ClinicalNotes:  state.ClinicalNotes,
					OutcomeSummary: state.OutcomeSummary,
				})
				if err != nil {
					return nil, err
				}
				ct, err := encryptSnapshotBytes(ctx, tx, env, keyStore, state.PatientID, meta.StreamType, notesBytes)
				if err != nil {
					return nil, err
				}
				wire.NotesCipher = ct
			}
			if state.ReferralNotes != "" {
				refBytes, err := json.Marshal(consultationReferralNotesPII{
					ReferralNotes: state.ReferralNotes,
				})
				if err != nil {
					return nil, err
				}
				ct, err := encryptSnapshotBytes(ctx, tx, env, keyStore, state.PatientID, meta.StreamType+".referral_notes", refBytes)
				if err != nil {
					return nil, err
				}
				wire.ReferralNotesCipher = ct
			}
			return json.Marshal(wire)
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) (domain.Consultation, error) {
			if meta.SchemaVersion != 1 && meta.SchemaVersion != SnapshotSchemaVersion {
				return domain.Consultation{}, fmt.Errorf("unsupported consultation snapshot schema version: %d", meta.SchemaVersion)
			}
			var wire consultationSnapshotWire
			if err := json.Unmarshal(payload, &wire); err != nil {
				return domain.Consultation{}, err
			}
			st := domain.Consultation{
				ID:                wire.ID,
				Exists:            wire.Exists,
				QueueID:           wire.QueueID,
				EntryID:           wire.EntryID,
				PatientID:         wire.PatientID,
				TicketNumber:      wire.TicketNumber,
				RoomCode:          wire.RoomCode,
				TriagePriority:    wire.TriagePriority,
				ClinicianID:       wire.ClinicianID,
				Status:            wire.Status,
				OutcomeCode:       wire.OutcomeCode,
				ReferralSpecialty: wire.ReferralSpecialty,
				AbortReason:       wire.AbortReason,
				OpenedAt:          wire.OpenedAt,
				StartedAt:         wire.StartedAt,
				CompletedAt:       wire.CompletedAt,
				AbortedAt:         wire.AbortedAt,
			}
			if len(wire.NotesCipher) > 0 {
				notesBytes, shredded, err := decryptSnapshotBytes(ctx, tx, env, keyStore, wire.PatientID, meta.StreamType, wire.NotesCipher)
				if err != nil {
					return domain.Consultation{}, err
				}
				if !shredded {
					var pii consultationNotesPII
					if err := json.Unmarshal(notesBytes, &pii); err != nil {
						return domain.Consultation{}, err
					}
					st.ClinicalNotes = pii.ClinicalNotes
					st.OutcomeSummary = pii.OutcomeSummary
				}
			}
			if len(wire.ReferralNotesCipher) > 0 {
				refBytes, shredded, err := decryptSnapshotBytes(ctx, tx, env, keyStore, wire.PatientID, meta.StreamType+".referral_notes", wire.ReferralNotesCipher)
				if err != nil {
					return domain.Consultation{}, err
				}
				if !shredded {
					var pii consultationReferralNotesPII
					if err := json.Unmarshal(refBytes, &pii); err != nil {
						return domain.Consultation{}, err
					}
					st.ReferralNotes = pii.ReferralNotes
				}
			}
			return st, nil
		},
	)
}

func encryptSnapshotBytes(
	ctx context.Context,
	tx pgx.Tx,
	env *envelope.Envelope,
	keyStore *encpostgres.Store,
	patientID, aadPurpose string,
	plaintext []byte,
) ([]byte, error) {
	// Order transformers [Gzip, encrypt]: compress plaintext before encrypting.
	gzBytes, err := gzipCompress(plaintext)
	if err != nil {
		return nil, err
	}
	key, err := keyStore.GetActiveKey(ctx, tx, concrypto.ScopePatientData, patientID)
	if err != nil {
		return nil, err
	}
	aad, err := messaging.BuildAAD(patientID, aadPurpose, SchemaName)
	if err != nil {
		return nil, err
	}
	return env.Encrypt(ctx, key, gzBytes, aad)
}

func decryptSnapshotBytes(
	ctx context.Context,
	tx pgx.Tx,
	env *envelope.Envelope,
	keyStore *encpostgres.Store,
	patientID, aadPurpose string,
	ciphertext []byte,
) (plaintext []byte, shredded bool, err error) {
	key, err := keyStore.GetActiveKey(ctx, tx, concrypto.ScopePatientData, patientID)
	if errors.Is(err, encryption.ErrKeyNotFound) {
		destroyed, dErr := keyStore.IsDestroyed(ctx, tx, concrypto.ScopePatientData, patientID)
		if dErr != nil {
			return nil, false, fmt.Errorf("check key tombstone for consultation snapshot: %w", dErr)
		}
		if destroyed {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("missing active key for non-erased consultation snapshot: %w", err)
	}
	if err != nil {
		return nil, false, err
	}
	aad, err := messaging.BuildAAD(patientID, aadPurpose, SchemaName)
	if err != nil {
		return nil, false, err
	}
	gzBytes, err := env.Decrypt(ctx, key, ciphertext, aad)
	if err != nil {
		return nil, false, err
	}
	out, err := gzipDecompress(gzBytes)
	if err != nil {
		return nil, false, err
	}
	return out, false, nil
}
