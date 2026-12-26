package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"
	"github.com/jackc/pgx/v5"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
)

// ConsultationSnapshotWire is the on-disk snapshot DTO for Consultation.
// NotesCT and SummaryCT hold per-field ciphertext encrypted under patient_pii/<patient_id>,
// keeping non-PII consultation metadata readable after erasure.
type ConsultationSnapshotWire struct {
	ID            uuid.UUID `json:"id"`
	Exists        bool      `json:"exists"`
	TicketID      uuid.UUID `json:"ticket_id"`
	PatientID     uuid.UUID `json:"patient_id"`
	ClinicianID   uuid.UUID `json:"clinician_id"`
	Status        string    `json:"status"`
	NotesCT       []byte    `json:"notes_ct,omitempty"`
	OutcomeCode   string    `json:"outcome_code"`
	SummaryCT     []byte    `json:"summary_ct,omitempty"`
	PatientErased bool      `json:"patient_erased"`
	StartedAt     time.Time `json:"started_at"`
	CompletedAt   time.Time `json:"completed_at"`
	ErasedAt      time.Time `json:"erased_at"`
}

// NewConsultationSnapshotCodec returns a snapshot.Codec[domain.Consultation] that stores
// per-field ciphertext for Notes and Summary under the patient's erasable DEK.
func NewConsultationSnapshotCodec(keyStore *encryptionpg.Store, env *envelope.Envelope) snapshot.Codec[domain.Consultation] {
	return snapshot.FuncCodec(
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, s domain.Consultation) ([]byte, error) {
			w := ConsultationSnapshotWire{
				ID:            s.ID,
				Exists:        s.Exists,
				TicketID:      s.TicketID,
				PatientID:     s.PatientID,
				ClinicianID:   s.ClinicianID,
				Status:        s.Status,
				OutcomeCode:   s.OutcomeCode,
				PatientErased: s.PatientErased,
				StartedAt:     s.StartedAt,
				CompletedAt:   s.CompletedAt,
				ErasedAt:      s.ErasedAt,
			}
			if !s.PatientErased && (s.Notes != "" || s.Summary != "") {
				pid := s.PatientID.String()
				key, err := keyStore.GetActiveKey(ctx, tx, PatientPIIScope, pid)
				if err != nil {
					return nil, fmt.Errorf("snapshot encrypt get key: %w", err)
				}
				sess, err := env.OpenSession(ctx, key)
				if err != nil {
					return nil, fmt.Errorf("snapshot encrypt open session: %w", err)
				}
				defer sess.Close()
				if s.Notes != "" {
					ct, err := sess.Encrypt([]byte(s.Notes), []byte("consultations:snapshot:"+meta.StreamID+":notes"))
					if err != nil {
						return nil, fmt.Errorf("snapshot encrypt notes: %w", err)
					}
					w.NotesCT = ct
				}
				if s.Summary != "" {
					ct, err := sess.Encrypt([]byte(s.Summary), []byte("consultations:snapshot:"+meta.StreamID+":summary"))
					if err != nil {
						return nil, fmt.Errorf("snapshot encrypt summary: %w", err)
					}
					w.SummaryCT = ct
				}
			}
			return json.Marshal(w)
		},
		func(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) (domain.Consultation, error) {
			var w ConsultationSnapshotWire
			if err := json.Unmarshal(payload, &w); err != nil {
				return domain.Consultation{}, fmt.Errorf("snapshot decode unmarshal: %w", err)
			}
			s := domain.Consultation{
				ID:            w.ID,
				Exists:        w.Exists,
				TicketID:      w.TicketID,
				PatientID:     w.PatientID,
				ClinicianID:   w.ClinicianID,
				Status:        w.Status,
				OutcomeCode:   w.OutcomeCode,
				PatientErased: w.PatientErased,
				StartedAt:     w.StartedAt,
				CompletedAt:   w.CompletedAt,
				ErasedAt:      w.ErasedAt,
			}
			if len(w.NotesCT) > 0 || len(w.SummaryCT) > 0 {
				pid := w.PatientID.String()
				key, err := keyStore.GetActiveKey(ctx, tx, PatientPIIScope, pid)
				if err != nil {
					if errors.Is(err, encryption.ErrKeyNotFound) {
						return s, nil
					}
					return domain.Consultation{}, fmt.Errorf("snapshot decrypt get key: %w", err)
				}
				sess, err := env.OpenSession(ctx, key)
				if err != nil {
					return domain.Consultation{}, fmt.Errorf("snapshot decrypt open session: %w", err)
				}
				defer sess.Close()
				if len(w.NotesCT) > 0 {
					pt, err := sess.Decrypt(w.NotesCT, []byte("consultations:snapshot:"+meta.StreamID+":notes"))
					if err != nil {
						return domain.Consultation{}, fmt.Errorf("snapshot decrypt notes: %w", err)
					}
					s.Notes = string(pt)
				}
				if len(w.SummaryCT) > 0 {
					pt, err := sess.Decrypt(w.SummaryCT, []byte("consultations:snapshot:"+meta.StreamID+":summary"))
					if err != nil {
						return domain.Consultation{}, fmt.Errorf("snapshot decrypt summary: %w", err)
					}
					s.Summary = string(pt)
				}
			}
			return s, nil
		},
	)
}
