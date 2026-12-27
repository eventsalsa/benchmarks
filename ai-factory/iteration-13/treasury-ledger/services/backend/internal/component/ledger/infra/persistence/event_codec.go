package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
)

const bcName = "ledger"

// EventCodec implements cqrspostgres.EventCodec[any] backed by eventmap-gen
// and version-pinned rotatable envelope encryption.
type EventCodec struct {
	codec    *Codec[CodecDeps]
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

var _ cqrspostgres.EventCodec[any] = (*EventCodec)(nil)

// NewEventCodec constructs a ledger EventCodec with custom encryption codecs.
func NewEventCodec(env *envelope.Envelope, keyStore *encpostgres.Store) (*EventCodec, error) {
	if env == nil {
		return nil, fmt.Errorf("ledger EventCodec: env must not be nil")
	}
	if keyStore == nil {
		return nil, fmt.Errorf("ledger EventCodec: keyStore must not be nil")
	}
	custom := CustomCodecs[CodecDeps]{
		AccountOpenedV1AccountNumber: FieldCodec[CodecDeps, eventsv1.AccountOpened, string]{
			Encode: func(ctx context.Context, d CodecDeps, streamType, streamID string, _ eventsv1.AccountOpened, val string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(streamID, streamType+":account_number", bcName)
				if err != nil {
					return nil, err
				}
				return encodeRotatable(ctx, d, AccountKeyScope, streamID, val, aad)
			},
			Decode: func(ctx context.Context, d CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				aad, err := messaging.BuildAAD(pe.StreamID, pe.StreamType+":account_number", bcName)
				if err != nil {
					return "", err
				}
				return decodeRotatable(ctx, d, AccountKeyScope, pe.StreamID, raw, aad)
			},
		},
		AccountOpenedV1RoutingNumber: FieldCodec[CodecDeps, eventsv1.AccountOpened, string]{
			Encode: func(ctx context.Context, d CodecDeps, streamType, streamID string, _ eventsv1.AccountOpened, val string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(streamID, streamType+":routing_number", bcName)
				if err != nil {
					return nil, err
				}
				return encodeRotatable(ctx, d, AccountKeyScope, streamID, val, aad)
			},
			Decode: func(ctx context.Context, d CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				aad, err := messaging.BuildAAD(pe.StreamID, pe.StreamType+":routing_number", bcName)
				if err != nil {
					return "", err
				}
				return decodeRotatable(ctx, d, AccountKeyScope, pe.StreamID, raw, aad)
			},
		},
	}
	codec, err := NewCodec(custom)
	if err != nil {
		return nil, err
	}
	return &EventCodec{
		codec:    codec,
		env:      env,
		keyStore: keyStore,
	}, nil
}

// Encode encodes domain events into store.Event records using a stack-scoped SessionCache.
func (c *EventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := NewSessionCache(c.env)
	defer sessions.Close()

	deps := CodecDeps{DBTX: db, KeyStore: c.keyStore, Sessions: sessions}
	var opts []Option
	if obs, ok := cqrs.ObservabilityFromContext(ctx); ok {
		if obs.TraceID != "" {
			opts = append(opts, WithTraceID(obs.TraceID))
		}
		if obs.CommandID != "" {
			opts = append(opts, WithCausationID(obs.CommandID))
		} else if obs.CausationID != "" {
			opts = append(opts, WithCausationID(obs.CausationID))
		}
	}

	out := make([]store.Event, 0, len(events))
	for _, ev := range events {
		encoded, err := c.codec.Encode(ctx, deps, streamType, streamID, ev, opts...)
		if err != nil {
			return nil, err
		}
		out = append(out, encoded)
	}
	return out, nil
}

// Decode decodes persisted events back into domain events using a stack-scoped SessionCache.
func (c *EventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := NewSessionCache(c.env)
	defer sessions.Close()

	deps := CodecDeps{DBTX: db, KeyStore: c.keyStore, Sessions: sessions}
	out := make([]any, 0, len(events))
	for i := range events {
		decoded, err := c.codec.Decode(ctx, deps, events[i])
		if err != nil {
			return nil, err
		}
		out = append(out, decoded)
	}
	return out, nil
}
