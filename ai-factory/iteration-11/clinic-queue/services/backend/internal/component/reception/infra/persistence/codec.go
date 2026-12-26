package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
)

// Stream types owned by reception.
const (
	StreamTypePatient    = "reception.patient"
	StreamTypeQueueEntry = "reception.queue_entry"
)

// EventCodec adapts the generated Codec[CryptoDep] to cqrspostgres.EventCodec[any].
type EventCodec struct {
	crypto *Crypto
	inner  *Codec[CryptoDep]
}

// NewEventCodec wires all @encrypt(erasable) field codecs into the generated eventmap-gen codec.
func NewEventCodec(crypto *Crypto) (*EventCodec, error) {
	extractPatientID := func(pe store.PersistedEvent) (string, error) {
		var meta struct {
			PatientID string `json:"patient_id"`
		}
		if err := json.Unmarshal(pe.Payload, &meta); err != nil {
			return "", err
		}
		return meta.PatientID, nil
	}

	custom := CustomCodecs[CryptoDep]{
		PatientRegisteredV1FullName: FieldCodec[CryptoDep, eventsv1.PatientRegistered, string]{
			Encode: func(ctx context.Context, dep CryptoDep, _, _ string, ev eventsv1.PatientRegistered, val string) (json.RawMessage, error) {
				return crypto.EncryptJSON(ctx, dep, ev.PatientID.String(), "full_name", val)
			},
			Decode: func(ctx context.Context, dep CryptoDep, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return crypto.DecryptJSON(ctx, dep, pe.StreamID, "full_name", raw)
			},
		},
		PatientRegisteredV1Email: FieldCodec[CryptoDep, eventsv1.PatientRegistered, string]{
			Encode: func(ctx context.Context, dep CryptoDep, _, _ string, ev eventsv1.PatientRegistered, val string) (json.RawMessage, error) {
				return crypto.EncryptJSON(ctx, dep, ev.PatientID.String(), "email", val)
			},
			Decode: func(ctx context.Context, dep CryptoDep, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return crypto.DecryptJSON(ctx, dep, pe.StreamID, "email", raw)
			},
		},
		PatientRegisteredV1Phone: FieldCodec[CryptoDep, eventsv1.PatientRegistered, string]{
			Encode: func(ctx context.Context, dep CryptoDep, _, _ string, ev eventsv1.PatientRegistered, val string) (json.RawMessage, error) {
				return crypto.EncryptJSON(ctx, dep, ev.PatientID.String(), "phone", val)
			},
			Decode: func(ctx context.Context, dep CryptoDep, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return crypto.DecryptJSON(ctx, dep, pe.StreamID, "phone", raw)
			},
		},
		PatientRegisteredV1DateOfBirth: FieldCodec[CryptoDep, eventsv1.PatientRegistered, string]{
			Encode: func(ctx context.Context, dep CryptoDep, _, _ string, ev eventsv1.PatientRegistered, val string) (json.RawMessage, error) {
				return crypto.EncryptJSON(ctx, dep, ev.PatientID.String(), "date_of_birth", val)
			},
			Decode: func(ctx context.Context, dep CryptoDep, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return crypto.DecryptJSON(ctx, dep, pe.StreamID, "date_of_birth", raw)
			},
		},
		PatientCheckedInV1ReasonForVisit: FieldCodec[CryptoDep, eventsv1.PatientCheckedIn, string]{
			Encode: func(ctx context.Context, dep CryptoDep, _, _ string, ev eventsv1.PatientCheckedIn, val string) (json.RawMessage, error) {
				return crypto.EncryptJSON(ctx, dep, ev.PatientID.String(), "reason_for_visit", val)
			},
			Decode: func(ctx context.Context, dep CryptoDep, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				pid, err := extractPatientID(pe)
				if err != nil {
					return "", err
				}
				return crypto.DecryptJSON(ctx, dep, pid, "reason_for_visit", raw)
			},
		},
	}

	inner, err := NewCodec(custom)
	if err != nil {
		return nil, fmt.Errorf("reception NewCodec: %w", err)
	}
	return &EventCodec{crypto: crypto, inner: inner}, nil
}

// Encode encodes a batch of domain events using a single stack-scoped SessionCache.
func (c *EventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := NewSessionCache(c.crypto.KeyStore, c.crypto.Env)
	defer sessions.Close()
	dep := CryptoDep{DB: db, Sessions: sessions}

	out := make([]store.Event, 0, len(events))
	for _, ev := range events {
		se, err := c.inner.Encode(ctx, dep, streamType, streamID, ev)
		if err != nil {
			return nil, err
		}
		out = append(out, se)
	}
	return out, nil
}

// Decode decodes a batch of persisted events using a single stack-scoped SessionCache.
func (c *EventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := NewSessionCache(c.crypto.KeyStore, c.crypto.Env)
	defer sessions.Close()
	dep := CryptoDep{DB: db, Sessions: sessions}

	out := make([]any, 0, len(events))
	for _, pe := range events {
		ev, err := c.inner.Decode(ctx, dep, pe)
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, nil
}

// DecodeOne decodes a single persisted event using an explicit DBTX.
func (c *EventCodec) DecodeOne(ctx context.Context, db DBTX, pe store.PersistedEvent) (any, error) {
	sessions := NewSessionCache(c.crypto.KeyStore, c.crypto.Env)
	defer sessions.Close()
	return c.inner.Decode(ctx, CryptoDep{DB: db, Sessions: sessions}, pe)
}

var _ cqrspostgres.EventCodec[any] = (*EventCodec)(nil)
