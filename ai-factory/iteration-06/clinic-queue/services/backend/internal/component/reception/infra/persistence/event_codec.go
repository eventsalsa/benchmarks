package persistence

import (
	"context"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"
)

// FieldDeps carries the explicit transaction-scoped dependencies passed to
// generated custom field codecs.
type FieldDeps struct {
	DB       DBTX
	Keys     *encryptionpostgres.Store
	Env      *envelope.Envelope
	Sessions *SessionCache
}

// CodecDeps carries codec dependencies shared across a unit of work.
type CodecDeps struct {
	Keys *encryptionpostgres.Store
	Env  *envelope.Envelope
}

// EventCodec adapts the generated eventmap codec to cqrspostgres.EventCodec,
// managing a stack-scoped SessionCache per batch call.
type EventCodec struct {
	deps CodecDeps
	base *Codec[FieldDeps]
}

// NewEventCodec builds the reception event codec with encrypted patient PII fields.
func NewEventCodec(deps CodecDeps) (*EventCodec, error) {
	if deps.Keys == nil || deps.Env == nil {
		panic("reception persistence: keys and envelope are required")
	}
	codec, err := NewCodec(CustomCodecs[FieldDeps]{
		PatientRegisteredV1FullName:   patientTextFieldCodec("full_name"),
		PatientRegisteredV1Email:      patientTextFieldCodec("email"),
		PatientRegisteredV1Phone:      patientTextFieldCodec("phone"),
		KioskTokenIssuedV1TokenSecret: kioskTokenSecretFieldCodec(),
	})
	if err != nil {
		return nil, err
	}
	return &EventCodec{deps: deps, base: codec}, nil
}

// Encode implements cqrspostgres.EventCodec.
func (c *EventCodec) Encode(
	ctx context.Context,
	db cqrspostgres.DBTX,
	streamType, streamID string,
	events []any,
) ([]store.Event, error) {
	sessions := NewSessionCache()
	defer sessions.Close()
	dep := FieldDeps{DB: db, Keys: c.deps.Keys, Env: c.deps.Env, Sessions: sessions}
	out := make([]store.Event, 0, len(events))
	for i := range events {
		se, err := c.base.Encode(ctx, dep, streamType, streamID, events[i])
		if err != nil {
			return nil, err
		}
		out = append(out, se)
	}
	return out, nil
}

// Decode implements cqrspostgres.EventCodec.
func (c *EventCodec) Decode(
	ctx context.Context,
	db cqrspostgres.DBTX,
	events []store.PersistedEvent,
) ([]any, error) {
	sessions := NewSessionCache()
	defer sessions.Close()
	dep := FieldDeps{DB: db, Keys: c.deps.Keys, Env: c.deps.Env, Sessions: sessions}
	out := make([]any, 0, len(events))
	for i := range events {
		ev, err := c.base.Decode(ctx, dep, events[i])
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, nil
}

// DecodeOne decodes a single persisted event with its own session cache scope.
func (c *EventCodec) DecodeOne(
	ctx context.Context,
	db DBTX,
	pe store.PersistedEvent,
) (any, error) {
	sessions := NewSessionCache()
	defer sessions.Close()
	dep := FieldDeps{DB: db, Keys: c.deps.Keys, Env: c.deps.Env, Sessions: sessions}
	return c.base.Decode(ctx, dep, pe)
}

// DecodeBatch decodes persisted events reusing the supplied session cache.
func (c *EventCodec) DecodeBatch(
	ctx context.Context,
	db DBTX,
	sessions *SessionCache,
	events []store.PersistedEvent,
) ([]any, error) {
	dep := FieldDeps{DB: db, Keys: c.deps.Keys, Env: c.deps.Env, Sessions: sessions}
	out := make([]any, 0, len(events))
	for i := range events {
		ev, err := c.base.Decode(ctx, dep, events[i])
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, nil
}
