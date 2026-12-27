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

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

const bcName = "transfers"

// EventCodec implements cqrspostgres.EventCodec[any] backed by eventmap-gen
// and version-pinned rotatable envelope encryption.
type EventCodec struct {
	codec    *Codec[CodecDeps]
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

var _ cqrspostgres.EventCodec[any] = (*EventCodec)(nil)

// NewEventCodec constructs a transfers EventCodec with custom encryption codecs.
func NewEventCodec(env *envelope.Envelope, keyStore *encpostgres.Store) (*EventCodec, error) {
	if env == nil {
		return nil, fmt.Errorf("transfers EventCodec: env must not be nil")
	}
	if keyStore == nil {
		return nil, fmt.Errorf("transfers EventCodec: keyStore must not be nil")
	}
	custom := CustomCodecs[CodecDeps]{
		TransferCreatedV1BeneficiaryAccountNumber: FieldCodec[CodecDeps, eventsv1.TransferCreated, string]{
			Encode: func(ctx context.Context, d CodecDeps, streamType, streamID string, _ eventsv1.TransferCreated, val string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(streamID, streamType+":beneficiary_account_number", bcName)
				if err != nil {
					return nil, err
				}
				return encodeRotatable(ctx, d, TransferKeyScope, streamID, val, aad)
			},
			Decode: func(ctx context.Context, d CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				aad, err := messaging.BuildAAD(pe.StreamID, pe.StreamType+":beneficiary_account_number", bcName)
				if err != nil {
					return "", err
				}
				return decodeRotatable(ctx, d, TransferKeyScope, pe.StreamID, raw, aad)
			},
		},
		TransferCreatedV1BeneficiaryRoutingNumber: FieldCodec[CodecDeps, eventsv1.TransferCreated, string]{
			Encode: func(ctx context.Context, d CodecDeps, streamType, streamID string, _ eventsv1.TransferCreated, val string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(streamID, streamType+":beneficiary_routing_number", bcName)
				if err != nil {
					return nil, err
				}
				return encodeRotatable(ctx, d, TransferKeyScope, streamID, val, aad)
			},
			Decode: func(ctx context.Context, d CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				aad, err := messaging.BuildAAD(pe.StreamID, pe.StreamType+":beneficiary_routing_number", bcName)
				if err != nil {
					return "", err
				}
				return decodeRotatable(ctx, d, TransferKeyScope, pe.StreamID, raw, aad)
			},
		},
		TransferCreatedV2BeneficiaryAccountNumber: FieldCodec[CodecDeps, eventsv2.TransferCreated, string]{
			Encode: func(ctx context.Context, d CodecDeps, streamType, streamID string, _ eventsv2.TransferCreated, val string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(streamID, streamType+":beneficiary_account_number", bcName)
				if err != nil {
					return nil, err
				}
				return encodeRotatable(ctx, d, TransferKeyScope, streamID, val, aad)
			},
			Decode: func(ctx context.Context, d CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				aad, err := messaging.BuildAAD(pe.StreamID, pe.StreamType+":beneficiary_account_number", bcName)
				if err != nil {
					return "", err
				}
				return decodeRotatable(ctx, d, TransferKeyScope, pe.StreamID, raw, aad)
			},
		},
		TransferCreatedV2BeneficiaryRoutingNumber: FieldCodec[CodecDeps, eventsv2.TransferCreated, string]{
			Encode: func(ctx context.Context, d CodecDeps, streamType, streamID string, _ eventsv2.TransferCreated, val string) (json.RawMessage, error) {
				aad, err := messaging.BuildAAD(streamID, streamType+":beneficiary_routing_number", bcName)
				if err != nil {
					return nil, err
				}
				return encodeRotatable(ctx, d, TransferKeyScope, streamID, val, aad)
			},
			Decode: func(ctx context.Context, d CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
				aad, err := messaging.BuildAAD(pe.StreamID, pe.StreamType+":beneficiary_routing_number", bcName)
				if err != nil {
					return "", err
				}
				return decodeRotatable(ctx, d, TransferKeyScope, pe.StreamID, raw, aad)
			},
		},
	}
	upcasters := Upcasters{
		TransferCreatedV1ToV2: func(old eventsv1.TransferCreated) (eventsv2.TransferCreated, error) {
			var ref *string
			if old.Reference != nil {
				r := *old.Reference
				ref = &r
			}
			return eventsv2.TransferCreated{
				TransferID:               old.TransferID,
				SourceAccountID:          old.SourceAccountID,
				DestinationAccountID:     old.DestinationAccountID,
				BeneficiaryName:          old.BeneficiaryName,
				BeneficiaryAccountNumber: old.BeneficiaryAccountNumber,
				BeneficiaryRoutingNumber: old.BeneficiaryRoutingNumber,
				AmountMinor:              old.AmountMinor,
				Currency:                 old.Currency,
				Reference:                ref,
				IdempotencyKey:           old.IdempotencyKey,
				CreatedBy:                old.CreatedBy,
				CreatedAt:                old.CreatedAt,
				RequiresApproval:         false,
			}, nil
		},
	}
	codec, err := NewCodec(custom, upcasters)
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
