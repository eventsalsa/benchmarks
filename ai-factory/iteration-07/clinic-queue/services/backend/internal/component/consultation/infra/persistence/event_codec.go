package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
)

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events -output . -package persistence -custom ConsultationStarted.BillingRef,ClinicalNoteRecorded.NoteText,FollowUpScheduled.Instructions

// EventCodec encodes and decodes consultation domain events with encrypted fields.
type EventCodec struct {
	codec    *Codec[*fieldDeps]
	keyStore *encryptionpostgres.Store
	env      *envelope.Envelope
}

var _ postgres.EventCodec[v1.Event] = (*EventCodec)(nil)

func NewEventCodec(keyStore *encryptionpostgres.Store, env *envelope.Envelope) (*EventCodec, error) {
	codec, err := NewCodec(CustomCodecs[*fieldDeps]{
		ConsultationStartedV1BillingRef: FieldCodec[*fieldDeps, v1.ConsultationStarted, string]{
			Encode: func(ctx context.Context, dep *fieldDeps, _, _ string, ev v1.ConsultationStarted, val string) (json.RawMessage, error) {
				return dep.encryptField(ctx, "consultation", ev.ConsultationID, fieldAAD("ConsultationStarted", "billing_ref"), val)
			},
			Decode: func(ctx context.Context, dep *fieldDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				subjectID := subjectFromPayload(pe.Payload, "consultation_id")
				return dep.decryptField(ctx, "consultation", subjectID, fieldAAD(pe.EventType, "billing_ref"), raw, false)
			},
		},
		ClinicalNoteRecordedV1NoteText: FieldCodec[*fieldDeps, v1.ClinicalNoteRecorded, string]{
			Encode: func(ctx context.Context, dep *fieldDeps, _, _ string, ev v1.ClinicalNoteRecorded, val string) (json.RawMessage, error) {
				return dep.encryptField(ctx, "patient", ev.PatientID, fieldAAD("ClinicalNoteRecorded", "note_text"), val)
			},
			Decode: func(ctx context.Context, dep *fieldDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				subjectID := subjectFromPayload(pe.Payload, "patient_id")
				return dep.decryptField(ctx, "patient", subjectID, fieldAAD(pe.EventType, "note_text"), raw, true)
			},
		},
		FollowUpScheduledV1Instructions: FieldCodec[*fieldDeps, v1.FollowUpScheduled, string]{
			Encode: func(ctx context.Context, dep *fieldDeps, _, _ string, ev v1.FollowUpScheduled, val string) (json.RawMessage, error) {
				return dep.encryptField(ctx, "patient", ev.PatientID, fieldAAD("FollowUpScheduled", "instructions"), val)
			},
			Decode: func(ctx context.Context, dep *fieldDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				subjectID := subjectFromPayload(pe.Payload, "patient_id")
				return dep.decryptField(ctx, "patient", subjectID, fieldAAD(pe.EventType, "instructions"), raw, true)
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return &EventCodec{codec: codec, keyStore: keyStore, env: env}, nil
}

func (c *EventCodec) Encode(
	ctx context.Context,
	db postgres.DBTX,
	streamType, streamID string,
	events []v1.Event,
) ([]store.Event, error) {
	deps := newFieldDeps(db, c.keyStore, c.env)
	defer deps.Close()
	encoded := make([]store.Event, len(events))
	for i, event := range events {
		se, err := c.codec.Encode(ctx, deps, streamType, streamID, event)
		if err != nil {
			return nil, err
		}
		encoded[i] = se
	}
	return encoded, nil
}

func (c *EventCodec) Decode(
	ctx context.Context,
	db postgres.DBTX,
	persisted []store.PersistedEvent,
) ([]v1.Event, error) {
	deps := newFieldDeps(db, c.keyStore, c.env)
	defer deps.Close()
	decoded := make([]v1.Event, len(persisted))
	for i, pe := range persisted {
		raw, err := c.codec.Decode(ctx, deps, pe)
		if err != nil {
			return nil, err
		}
		event, ok := raw.(v1.Event)
		if !ok {
			return nil, fmt.Errorf("consultation event codec: decoded event %T does not implement v1.Event", raw)
		}
		decoded[i] = event
	}
	return decoded, nil
}

// DecryptBillingRef decrypts the stored billing_ref ciphertext envelope using its pinned key version.
func DecryptBillingRef(
	ctx context.Context,
	db DBTX,
	keyStore *encryptionpostgres.Store,
	env *envelope.Envelope,
	consultationID string,
	raw []byte,
) (string, error) {
	deps := newFieldDeps(db, keyStore, env)
	defer deps.Close()
	return deps.decryptField(ctx, "consultation", consultationID, fieldAAD("ConsultationStarted", "billing_ref"), json.RawMessage(raw), false)
}
