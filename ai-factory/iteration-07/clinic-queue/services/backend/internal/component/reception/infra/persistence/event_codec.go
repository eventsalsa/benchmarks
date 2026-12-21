package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

//go:generate go run eventsalsa.dev/store/cmd/eventmap-gen -input ../../domain/events -output . -package persistence -custom PatientRegistered.FullName,PatientRegistered.ContactPhone,PatientContactUpdated.ContactPhone,PatientCheckedIn.VisitReason

// EventCodec encodes and decodes reception domain events with encrypted fields.
type EventCodec struct {
	codec    *Codec[*fieldDeps]
	keyStore *encryptionpostgres.Store
	env      *envelope.Envelope
}

var _ postgres.EventCodec[v1.Event] = (*EventCodec)(nil)

func NewEventCodec(keyStore *encryptionpostgres.Store, env *envelope.Envelope) (*EventCodec, error) {
	codec, err := NewCodec(CustomCodecs[*fieldDeps]{
		PatientRegisteredV1FullName: FieldCodec[*fieldDeps, v1.PatientRegistered, string]{
			Encode: func(ctx context.Context, dep *fieldDeps, _, _ string, ev v1.PatientRegistered, val string) (json.RawMessage, error) {
				return dep.encryptErasable(ctx, "patient", ev.PatientID, "PatientRegistered", "full_name", val)
			},
			Decode: func(ctx context.Context, dep *fieldDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				subjectID := subjectFromPayload(pe.Payload, "patient_id")
				return dep.decryptErasable(ctx, "patient", subjectID, fieldAAD(pe.EventType, "full_name"), raw)
			},
		},
		PatientRegisteredV1ContactPhone: FieldCodec[*fieldDeps, v1.PatientRegistered, string]{
			Encode: func(ctx context.Context, dep *fieldDeps, _, _ string, ev v1.PatientRegistered, val string) (json.RawMessage, error) {
				return dep.encryptErasable(ctx, "patient", ev.PatientID, "PatientRegistered", "contact_phone", val)
			},
			Decode: func(ctx context.Context, dep *fieldDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				subjectID := subjectFromPayload(pe.Payload, "patient_id")
				return dep.decryptErasable(ctx, "patient", subjectID, fieldAAD(pe.EventType, "contact_phone"), raw)
			},
		},
		PatientContactUpdatedV1ContactPhone: FieldCodec[*fieldDeps, v1.PatientContactUpdated, string]{
			Encode: func(ctx context.Context, dep *fieldDeps, _, _ string, ev v1.PatientContactUpdated, val string) (json.RawMessage, error) {
				return dep.encryptErasable(ctx, "patient", ev.PatientID, "PatientContactUpdated", "contact_phone", val)
			},
			Decode: func(ctx context.Context, dep *fieldDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				subjectID := subjectFromPayload(pe.Payload, "patient_id")
				return dep.decryptErasable(ctx, "patient", subjectID, fieldAAD(pe.EventType, "contact_phone"), raw)
			},
		},
		PatientCheckedInV1VisitReason: FieldCodec[*fieldDeps, v1.PatientCheckedIn, string]{
			Encode: func(ctx context.Context, dep *fieldDeps, _, _ string, ev v1.PatientCheckedIn, val string) (json.RawMessage, error) {
				return dep.encryptErasable(ctx, "patient", ev.PatientID, "PatientCheckedIn", "visit_reason", val)
			},
			Decode: func(ctx context.Context, dep *fieldDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				subjectID := subjectFromPayload(pe.Payload, "patient_id")
				return dep.decryptErasable(ctx, "patient", subjectID, fieldAAD(pe.EventType, "visit_reason"), raw)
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
			return nil, fmt.Errorf("reception event codec: decoded event %T does not implement v1.Event", raw)
		}
		decoded[i] = event
	}
	return decoded, nil
}
