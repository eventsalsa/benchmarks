package persistence

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/snapshot"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain"
)

type patientSnapshotWire struct {
	PatientID    string          `json:"patient_id"`
	FullName     json.RawMessage `json:"full_name"`
	ContactPhone json.RawMessage `json:"contact_phone"`
	RegisteredAt string          `json:"registered_at"`
	UpdatedAt    string          `json:"updated_at"`
	ErasedAt     string          `json:"erased_at"`
	Registered   bool            `json:"registered"`
	Erased       bool            `json:"erased"`
}

type patientSnapshotCodec struct {
	keyStore *encryptionpostgres.Store
	env      *envelope.Envelope
}

func NewPatientSnapshotCodec(keyStore *encryptionpostgres.Store, env *envelope.Envelope) snapshot.Codec[domain.Patient] {
	return &patientSnapshotCodec{keyStore: keyStore, env: env}
}

func (c *patientSnapshotCodec) Encode(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, state domain.Patient) ([]byte, error) {
	deps := newFieldDeps(tx, c.keyStore, c.env)
	defer deps.Close()
	patientID := state.PatientID
	if patientID == "" {
		patientID = meta.StreamID
	}
	fullName, err := deps.encryptField(ctx, "patient", patientID, snapshotFieldAAD(meta.StreamType, "full_name"), state.FullName)
	if err != nil {
		return nil, err
	}
	contactPhone, err := deps.encryptField(ctx, "patient", patientID, snapshotFieldAAD(meta.StreamType, "contact_phone"), state.ContactPhone)
	if err != nil {
		return nil, err
	}
	return json.Marshal(patientSnapshotWire{
		PatientID:    patientID,
		FullName:     fullName,
		ContactPhone: contactPhone,
		RegisteredAt: state.RegisteredAt,
		UpdatedAt:    state.UpdatedAt,
		ErasedAt:     state.ErasedAt,
		Registered:   state.Registered,
		Erased:       state.Erased,
	})
}

func (c *patientSnapshotCodec) Decode(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) (domain.Patient, error) {
	var wire patientSnapshotWire
	if err := json.Unmarshal(payload, &wire); err != nil {
		var zero domain.Patient
		return zero, err
	}
	deps := newFieldDeps(tx, c.keyStore, c.env)
	defer deps.Close()
	patientID := wire.PatientID
	if patientID == "" {
		patientID = meta.StreamID
	}
	fullName, err := deps.decryptField(ctx, "patient", patientID, snapshotFieldAAD(meta.StreamType, "full_name"), wire.FullName, true)
	if err != nil {
		return domain.Patient{}, err
	}
	contactPhone, err := deps.decryptField(ctx, "patient", patientID, snapshotFieldAAD(meta.StreamType, "contact_phone"), wire.ContactPhone, true)
	if err != nil {
		return domain.Patient{}, err
	}
	return domain.Patient{
		PatientID:    patientID,
		FullName:     fullName,
		ContactPhone: contactPhone,
		RegisteredAt: wire.RegisteredAt,
		UpdatedAt:    wire.UpdatedAt,
		ErasedAt:     wire.ErasedAt,
		Registered:   wire.Registered,
		Erased:       wire.Erased,
	}, nil
}

type queueEntrySnapshotWire struct {
	EntryID     string          `json:"entry_id"`
	PatientID   string          `json:"patient_id"`
	Priority    string          `json:"priority"`
	VisitReason json.RawMessage `json:"visit_reason"`
	CheckedInAt string          `json:"checked_in_at"`
	Room        string          `json:"room"`
	CalledAt    string          `json:"called_at"`
	ReasonCode  string          `json:"reason_code"`
	CancelledAt string          `json:"cancelled_at"`
	MarkedAt    string          `json:"marked_at"`
	Status      string          `json:"status"`
	CheckedIn   bool            `json:"checked_in"`
}

type queueEntrySnapshotCodec struct {
	keyStore *encryptionpostgres.Store
	env      *envelope.Envelope
}

func NewQueueEntrySnapshotCodec(keyStore *encryptionpostgres.Store, env *envelope.Envelope) snapshot.Codec[domain.QueueEntry] {
	return &queueEntrySnapshotCodec{keyStore: keyStore, env: env}
}

func (c *queueEntrySnapshotCodec) Encode(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, state domain.QueueEntry) ([]byte, error) {
	deps := newFieldDeps(tx, c.keyStore, c.env)
	defer deps.Close()
	visitReason, err := deps.encryptField(ctx, "patient", state.PatientID, snapshotFieldAAD(meta.StreamType, "visit_reason"), state.VisitReason)
	if err != nil {
		return nil, err
	}
	return json.Marshal(queueEntrySnapshotWire{
		EntryID:     state.EntryID,
		PatientID:   state.PatientID,
		Priority:    state.Priority,
		VisitReason: visitReason,
		CheckedInAt: state.CheckedInAt,
		Room:        state.Room,
		CalledAt:    state.CalledAt,
		ReasonCode:  state.ReasonCode,
		CancelledAt: state.CancelledAt,
		MarkedAt:    state.MarkedAt,
		Status:      string(state.Status),
		CheckedIn:   state.CheckedIn,
	})
}

func (c *queueEntrySnapshotCodec) Decode(ctx context.Context, tx pgx.Tx, meta snapshot.PayloadMeta, payload []byte) (domain.QueueEntry, error) {
	var wire queueEntrySnapshotWire
	if err := json.Unmarshal(payload, &wire); err != nil {
		var zero domain.QueueEntry
		return zero, err
	}
	deps := newFieldDeps(tx, c.keyStore, c.env)
	defer deps.Close()
	visitReason, err := deps.decryptField(ctx, "patient", wire.PatientID, snapshotFieldAAD(meta.StreamType, "visit_reason"), wire.VisitReason, true)
	if err != nil {
		return domain.QueueEntry{}, err
	}
	return domain.QueueEntry{
		EntryID:     wire.EntryID,
		PatientID:   wire.PatientID,
		Priority:    wire.Priority,
		VisitReason: visitReason,
		CheckedInAt: wire.CheckedInAt,
		Room:        wire.Room,
		CalledAt:    wire.CalledAt,
		ReasonCode:  wire.ReasonCode,
		CancelledAt: wire.CancelledAt,
		MarkedAt:    wire.MarkedAt,
		Status:      domain.QueueStatus(wire.Status),
		CheckedIn:   wire.CheckedIn,
	}, nil
}
