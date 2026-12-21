package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"clinicqueue/internal/component/consultation/domain"
)

// ConsultationStreamType is the event store stream partition for Consultation aggregates.
const ConsultationStreamType = "Consultation"

type consultationSnapshotWire struct {
	ConsultationID  string    `json:"consultation_id"`
	VisitID         string    `json:"visit_id"`
	PatientID       string    `json:"patient_id"`
	ClinicID        string    `json:"clinic_id"`
	Room            string    `json:"room"`
	Status          string    `json:"status"`
	NotesEnc        string    `json:"notes_enc,omitempty"`
	NotesKeyVersion int       `json:"notes_key_version,omitempty"`
	OpenedAt        time.Time `json:"opened_at,omitempty"`
	NotesRecordedAt time.Time `json:"notes_recorded_at,omitempty"`
}

// ConsultationSnapshotCodec keeps routing fields plaintext and encrypts notes
// per field under scope "patient" keyed by patient_id.
type ConsultationSnapshotCodec struct {
	keys *encryptionpostgres.Store
	env  *envelope.Envelope
}

// NewConsultationSnapshotCodec constructs the consultation snapshot codec.
func NewConsultationSnapshotCodec(
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
) *ConsultationSnapshotCodec {
	if keys == nil || env == nil {
		panic("consultation persistence: keys and envelope are required")
	}
	return &ConsultationSnapshotCodec{keys: keys, env: env}
}

// Encode serializes a consultation snapshot wire DTO with encrypted notes.
func (c *ConsultationSnapshotCodec) Encode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	state domain.Consultation,
) ([]byte, error) {
	wire := consultationSnapshotWire{
		ConsultationID:  state.ConsultationID,
		VisitID:         state.VisitID,
		PatientID:       state.PatientID,
		ClinicID:        state.ClinicID,
		Room:            state.Room,
		Status:          state.Status,
		OpenedAt:        state.OpenedAt,
		NotesRecordedAt: state.NotesRecordedAt,
	}
	if state.Notes != "" {
		sessions := NewSessionCache()
		defer sessions.Close()
		ciphertext, keyVersion, err := EncryptStringWithActiveKey(
			ctx,
			tx,
			c.keys,
			c.env,
			sessions,
			PatientScope,
			state.PatientID,
			state.Notes,
		)
		if err != nil {
			return nil, err
		}
		wire.NotesEnc = ciphertext
		wire.NotesKeyVersion = keyVersion
	}
	return json.Marshal(wire)
}

// Decode restores a consultation snapshot, redacting notes to "" when the
// patient's encryption key no longer exists.
func (c *ConsultationSnapshotCodec) Decode(
	ctx context.Context,
	tx pgx.Tx,
	_ snapshot.PayloadMeta,
	payload []byte,
) (domain.Consultation, error) {
	var wire consultationSnapshotWire
	if err := json.Unmarshal(payload, &wire); err != nil {
		return domain.Consultation{}, err
	}
	state := domain.Consultation{
		ConsultationID:  wire.ConsultationID,
		VisitID:         wire.VisitID,
		PatientID:       wire.PatientID,
		ClinicID:        wire.ClinicID,
		Room:            wire.Room,
		Status:          wire.Status,
		OpenedAt:        wire.OpenedAt,
		NotesRecordedAt: wire.NotesRecordedAt,
	}
	if wire.NotesEnc == "" {
		return state, nil
	}
	sessions := NewSessionCache()
	defer sessions.Close()
	plaintext, err := DecryptStringWithKeyVersion(
		ctx,
		tx,
		c.keys,
		c.env,
		sessions,
		PatientScope,
		wire.PatientID,
		wire.NotesKeyVersion,
		wire.NotesEnc,
	)
	if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
		state.Notes = ""
		return state, nil
	}
	if err != nil {
		return domain.Consultation{}, err
	}
	state.Notes = plaintext
	return state, nil
}
