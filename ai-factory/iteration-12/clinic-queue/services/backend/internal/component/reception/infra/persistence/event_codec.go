package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpg "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	v1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	v2 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v2"
)

func defaultUpcasters() Upcasters {
	return Upcasters{
		PatientCheckedInV1ToV2: func(e v1.PatientCheckedIn) (v2.PatientCheckedIn, error) {
			return v2.PatientCheckedIn{
				QueueDate:      e.QueueDate,
				TicketID:       e.TicketID,
				PatientID:      e.PatientID,
				SequenceNumber: e.SequenceNumber,
				Priority:       domain.PriorityRoutine,
				CheckedInAt:    e.CheckedInAt,
			}, nil
		},
	}
}

func fieldAAD(patientID, fieldName string) []byte {
	return []byte("reception:" + patientID + ":" + fieldName)
}

// EventCodec implements cqrspostgres.EventCodec[any] with field-level envelope encryption.
type EventCodec struct {
	codec    *Codec[FieldDep]
	keyStore *encryptionpg.Store
	env      *envelope.Envelope
}

// NewEventCodec constructs the encrypted reception EventCodec.
func NewEventCodec(keyStore *encryptionpg.Store, env *envelope.Envelope) (*EventCodec, error) {
	custom := CustomCodecs[FieldDep]{
		PatientRegisteredV1FullName: FieldCodec[FieldDep, v1.PatientRegistered, string]{
			Encode: func(ctx context.Context, dep FieldDep, _, _ string, ev v1.PatientRegistered, val string) (json.RawMessage, error) {
				return EncodeEncryptedString(ctx, dep, ev.PatientID.String(), val, fieldAAD(ev.PatientID.String(), "full_name"))
			},
			Decode: func(ctx context.Context, dep FieldDep, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return DecodeEncryptedString(ctx, dep, pe.StreamID, raw, fieldAAD(pe.StreamID, "full_name"))
			},
		},
		PatientRegisteredV1Email: FieldCodec[FieldDep, v1.PatientRegistered, *string]{
			Encode: func(ctx context.Context, dep FieldDep, _, _ string, ev v1.PatientRegistered, val *string) (json.RawMessage, error) {
				return EncodeEncryptedStringPtr(ctx, dep, ev.PatientID.String(), val, fieldAAD(ev.PatientID.String(), "email"))
			},
			Decode: func(ctx context.Context, dep FieldDep, pe store.PersistedEvent, raw json.RawMessage) (*string, error) {
				return DecodeEncryptedStringPtr(ctx, dep, pe.StreamID, raw, fieldAAD(pe.StreamID, "email"))
			},
		},
		PatientRegisteredV1Phone: FieldCodec[FieldDep, v1.PatientRegistered, *string]{
			Encode: func(ctx context.Context, dep FieldDep, _, _ string, ev v1.PatientRegistered, val *string) (json.RawMessage, error) {
				return EncodeEncryptedStringPtr(ctx, dep, ev.PatientID.String(), val, fieldAAD(ev.PatientID.String(), "phone"))
			},
			Decode: func(ctx context.Context, dep FieldDep, pe store.PersistedEvent, raw json.RawMessage) (*string, error) {
				return DecodeEncryptedStringPtr(ctx, dep, pe.StreamID, raw, fieldAAD(pe.StreamID, "phone"))
			},
		},
	}
	c, err := NewCodec(custom, defaultUpcasters())
	if err != nil {
		return nil, err
	}
	return &EventCodec{
		codec:    c,
		keyStore: keyStore,
		env:      env,
	}, nil
}

// Encode encrypts and encodes a batch of domain events using the explicit DBTX.
func (e *EventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := NewSessionCache(e.keyStore, e.env)
	defer sessions.Close()
	dep := FieldDep{DB: db, Sessions: sessions}
	out := make([]store.Event, 0, len(events))
	for _, ev := range events {
		se, err := e.codec.Encode(ctx, dep, streamType, streamID, ev)
		if err != nil {
			return nil, fmt.Errorf("encode reception event %T: %w", ev, err)
		}
		out = append(out, se)
	}
	return out, nil
}

// Decode decodes and decrypts a batch of persisted events using the explicit DBTX.
func (e *EventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := NewSessionCache(e.keyStore, e.env)
	defer sessions.Close()
	dep := FieldDep{DB: db, Sessions: sessions}
	out := make([]any, 0, len(events))
	for _, pe := range events {
		ev, err := e.codec.Decode(ctx, dep, pe)
		if err != nil {
			return nil, fmt.Errorf("decode reception event %s: %w", pe.EventType, err)
		}
		out = append(out, ev)
	}
	return out, nil
}

// InnerCodec returns the underlying generated *Codec[FieldDep].
func (e *EventCodec) InnerCodec() *Codec[FieldDep] {
	return e.codec
}

// KeyStore returns the encryption key store.
func (e *EventCodec) KeyStore() *encryptionpg.Store {
	return e.keyStore
}

// Envelope returns the envelope encryptor.
func (e *EventCodec) Envelope() *envelope.Envelope {
	return e.env
}

// NewRedactedCodec builds a codec that skips DEK lookups and returns zero values for encrypted fields.
// Used by non-PII consumers and outbound relays.
func NewRedactedCodec() (*Codec[struct{}], error) {
	return NewCodec(CustomCodecs[struct{}]{
		PatientRegisteredV1FullName: FieldCodec[struct{}, v1.PatientRegistered, string]{
			Encode: func(context.Context, struct{}, string, string, v1.PatientRegistered, string) (json.RawMessage, error) {
				return json.RawMessage(`""`), nil
			},
			Decode: func(context.Context, struct{}, store.PersistedEvent, json.RawMessage) (string, error) {
				return "", nil
			},
		},
		PatientRegisteredV1Email: FieldCodec[struct{}, v1.PatientRegistered, *string]{
			Encode: func(context.Context, struct{}, string, string, v1.PatientRegistered, *string) (json.RawMessage, error) {
				return json.RawMessage("null"), nil
			},
			Decode: func(context.Context, struct{}, store.PersistedEvent, json.RawMessage) (*string, error) {
				return nil, nil
			},
		},
		PatientRegisteredV1Phone: FieldCodec[struct{}, v1.PatientRegistered, *string]{
			Encode: func(context.Context, struct{}, string, string, v1.PatientRegistered, *string) (json.RawMessage, error) {
				return json.RawMessage("null"), nil
			},
			Decode: func(context.Context, struct{}, store.PersistedEvent, json.RawMessage) (*string, error) {
				return nil, nil
			},
		},
	}, defaultUpcasters())
}
