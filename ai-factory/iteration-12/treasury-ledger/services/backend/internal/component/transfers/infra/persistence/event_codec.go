package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

// EventCodec implements cqrspostgres.EventCodec[any] backed by eventmap-gen
// custom field codecs and a per-batch stack-scoped SessionCache.
type EventCodec struct {
	codec    *Codec[FieldDeps]
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

// NewEventCodec constructs an encrypted EventCodec for the transfers context.
func NewEventCodec(env *envelope.Envelope, keyStore *encpostgres.Store) (*EventCodec, error) {
	codec, err := NewCodec(CustomCodecs[FieldDeps]{
		TransferInitiatedV1AccountNumber: FieldCodec[FieldDeps, eventsv1.TransferInitiated, string]{
			Encode: func(ctx context.Context, dep FieldDeps, _, streamID string, _ eventsv1.TransferInitiated, val string) (json.RawMessage, error) {
				return EncryptStringField(ctx, dep, streamID, "account_number", val)
			},
			Decode: func(ctx context.Context, dep FieldDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return DecryptStringField(ctx, dep, pe.StreamID, "account_number", raw)
			},
		},
		TransferInitiatedV1RoutingNumber: FieldCodec[FieldDeps, eventsv1.TransferInitiated, string]{
			Encode: func(ctx context.Context, dep FieldDeps, _, streamID string, _ eventsv1.TransferInitiated, val string) (json.RawMessage, error) {
				return EncryptStringField(ctx, dep, streamID, "routing_number", val)
			},
			Decode: func(ctx context.Context, dep FieldDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				return DecryptStringField(ctx, dep, pe.StreamID, "routing_number", raw)
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return &EventCodec{codec: codec, env: env, keyStore: keyStore}, nil
}

// Encode encodes a batch of domain events using a single stack-scoped SessionCache.
func (c *EventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := NewSessionCache(c.env, c.keyStore)
	defer sessions.Close()
	dep := FieldDeps{DB: db, Sessions: sessions}

	out := make([]store.Event, 0, len(events))
	for _, ev := range events {
		se, err := c.codec.Encode(ctx, dep, streamType, streamID, ev)
		if err != nil {
			return nil, fmt.Errorf("encode transfer event: %w", err)
		}
		out = append(out, se)
	}
	return out, nil
}

// Decode decodes a batch of persisted events using a single stack-scoped SessionCache.
func (c *EventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := NewSessionCache(c.env, c.keyStore)
	defer sessions.Close()
	dep := FieldDeps{DB: db, Sessions: sessions}

	out := make([]any, 0, len(events))
	for _, pe := range events {
		ev, err := c.codec.Decode(ctx, dep, pe)
		if err != nil {
			return nil, fmt.Errorf("decode transfer event %s: %w", pe.EventType, err)
		}
		out = append(out, ev)
	}
	return out, nil
}

// Codec returns the underlying generated eventmap Codec for inline projections.
func (c *EventCodec) Codec() *Codec[FieldDeps] {
	return c.codec
}

// NewDeps creates FieldDeps for standalone single-event decoding.
func (c *EventCodec) NewDeps(db cqrspostgres.DBTX) (FieldDeps, func()) {
	sessions := NewSessionCache(c.env, c.keyStore)
	return FieldDeps{DB: db, Sessions: sessions}, sessions.Close
}
