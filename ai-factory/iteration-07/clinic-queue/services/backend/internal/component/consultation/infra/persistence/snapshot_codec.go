package persistence

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain"
)

type noteSnapshotWire struct {
	NoteID     string          `json:"note_id"`
	NoteText   json.RawMessage `json:"note_text"`
	RecordedAt string          `json:"recorded_at"`
}

type consultationSnapshotWire struct {
	ConsultationID string             `json:"consultation_id"`
	EntryID        string             `json:"entry_id"`
	PatientID      string             `json:"patient_id"`
	Room           string             `json:"room"`
	OpenedAt       string             `json:"opened_at"`
	ClinicianID    string             `json:"clinician_id"`
	BillingRef     json.RawMessage    `json:"billing_ref"`
	StartedAt      string             `json:"started_at"`
	Notes          []noteSnapshotWire `json:"notes"`
	Outcome        string             `json:"outcome"`
	CompletedAt    string             `json:"completed_at"`
	ErasedAt       string             `json:"erased_at"`
	Status         string             `json:"status"`
	Opened         bool               `json:"opened"`
	Started        bool               `json:"started"`
	Completed      bool               `json:"completed"`
	Redacted       bool               `json:"redacted"`
}

type consultationSnapshotCodec struct {
	keyStore *encryptionpostgres.Store
	env      *envelope.Envelope
}

func NewConsultationSnapshotCodec(keyStore *encryptionpostgres.Store, env *envelope.Envelope) snapshot.Codec[domain.Consultation] {
	return &consultationSnapshotCodec{keyStore: keyStore, env: env}
}

func (c *consultationSnapshotCodec) Encode(
	ctx context.Context,
	tx pgx.Tx,
	meta snapshot.PayloadMeta,
	state domain.Consultation,
) ([]byte, error) {
	deps := newFieldDeps(tx, c.keyStore, c.env)
	defer deps.Close()
	consultationID := state.ConsultationID
	if consultationID == "" {
		consultationID = meta.StreamID
	}
	billingRef, err := deps.encryptField(
		ctx,
		"consultation",
		consultationID,
		snapshotFieldAAD(meta.StreamType, "billing_ref"),
		state.BillingRef,
	)
	if err != nil {
		return nil, err
	}
	notes := make([]noteSnapshotWire, len(state.Notes))
	for i, note := range state.Notes {
		noteText, encErr := deps.encryptField(
			ctx,
			"patient",
			state.PatientID,
			snapshotFieldAAD(meta.StreamType, "note_text:"+note.NoteID),
			note.NoteText,
		)
		if encErr != nil {
			return nil, encErr
		}
		notes[i] = noteSnapshotWire{NoteID: note.NoteID, NoteText: noteText, RecordedAt: note.RecordedAt}
	}
	return json.Marshal(consultationSnapshotWire{
		ConsultationID: consultationID,
		EntryID:        state.EntryID,
		PatientID:      state.PatientID,
		Room:           state.Room,
		OpenedAt:       state.OpenedAt,
		ClinicianID:    state.ClinicianID,
		BillingRef:     billingRef,
		StartedAt:      state.StartedAt,
		Notes:          notes,
		Outcome:        state.Outcome,
		CompletedAt:    state.CompletedAt,
		ErasedAt:       state.ErasedAt,
		Status:         string(state.Status),
		Opened:         state.Opened,
		Started:        state.Started,
		Completed:      state.Completed,
		Redacted:       state.Redacted,
	})
}

func (c *consultationSnapshotCodec) Decode(
	ctx context.Context,
	tx pgx.Tx,
	meta snapshot.PayloadMeta,
	payload []byte,
) (domain.Consultation, error) {
	var wire consultationSnapshotWire
	if err := json.Unmarshal(payload, &wire); err != nil {
		var zero domain.Consultation
		return zero, err
	}
	deps := newFieldDeps(tx, c.keyStore, c.env)
	defer deps.Close()
	consultationID := wire.ConsultationID
	if consultationID == "" {
		consultationID = meta.StreamID
	}
	billingRef, err := deps.decryptField(
		ctx,
		"consultation",
		consultationID,
		snapshotFieldAAD(meta.StreamType, "billing_ref"),
		wire.BillingRef,
		false,
	)
	if err != nil {
		return domain.Consultation{}, err
	}
	notes := make([]domain.Note, len(wire.Notes))
	for i, note := range wire.Notes {
		noteText, decErr := deps.decryptField(
			ctx,
			"patient",
			wire.PatientID,
			snapshotFieldAAD(meta.StreamType, "note_text:"+note.NoteID),
			note.NoteText,
			true,
		)
		if decErr != nil {
			return domain.Consultation{}, decErr
		}
		notes[i] = domain.Note{NoteID: note.NoteID, NoteText: noteText, RecordedAt: note.RecordedAt}
	}
	return domain.Consultation{
		ConsultationID: consultationID,
		EntryID:        wire.EntryID,
		PatientID:      wire.PatientID,
		Room:           wire.Room,
		OpenedAt:       wire.OpenedAt,
		ClinicianID:    wire.ClinicianID,
		BillingRef:     billingRef,
		StartedAt:      wire.StartedAt,
		Notes:          notes,
		Outcome:        wire.Outcome,
		CompletedAt:    wire.CompletedAt,
		ErasedAt:       wire.ErasedAt,
		Status:         domain.ConsultationStatus(wire.Status),
		Opened:         wire.Opened,
		Started:        wire.Started,
		Completed:      wire.Completed,
		Redacted:       wire.Redacted,
	}, nil
}
