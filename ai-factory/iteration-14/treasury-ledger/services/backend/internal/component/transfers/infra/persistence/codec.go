package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

// CodecDeps carries explicit per-call dependencies for custom encrypted event fields.
type CodecDeps struct {
	DBTX     cqrspostgres.DBTX
	Sessions *SessionCache
	Redact   bool
}

// TransferEventCodec implements cqrspostgres.EventCodec[any] using the generated
// eventmap-gen Codec with subject-scoped erasable envelope encryption and v1->v2 upcasting.
type TransferEventCodec struct {
	inner    *Codec[CodecDeps]
	env      *envelope.Envelope
	keyStore *encpostgres.Store
}

var _ cqrspostgres.EventCodec[any] = (*TransferEventCodec)(nil)

// NewTransferEventCodec constructs a TransferEventCodec bound to env and keyStore.
func NewTransferEventCodec(env *envelope.Envelope, keyStore *encpostgres.Store) (*TransferEventCodec, error) {
	if env == nil {
		return nil, errors.New("transfers persistence: envelope must not be nil")
	}
	if keyStore == nil {
		return nil, errors.New("transfers persistence: keyStore must not be nil")
	}

	encodeString := func(ctx context.Context, dep CodecDeps, streamID, field, plaintext string) (json.RawMessage, error) {
		if dep.DBTX == nil || dep.Sessions == nil {
			return nil, fmt.Errorf("transfers codec encode %s: missing dbtx or session cache", field)
		}
		// Never fall back to CreateKey here; CreateKey runs strictly inside InitiateTransfer.
		key, err := keyStore.GetActiveKey(ctx, dep.DBTX, EncryptionScopeBankDetails, streamID)
		if err != nil {
			return nil, fmt.Errorf("get active DEK for %s: %w", field, err)
		}
		aad, err := messaging.BuildAAD(streamID, "TransferInitiated:"+field, BoundedContextName)
		if err != nil {
			return nil, err
		}
		sess, err := dep.Sessions.Open(ctx, key)
		if err != nil {
			return nil, err
		}
		ct, err := sess.EncryptString(plaintext, aad)
		if err != nil {
			return nil, err
		}
		return json.Marshal(ct)
	}

	decodeString := func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, field string, raw json.RawMessage) (string, error) {
		if dep.Redact {
			return "", nil
		}
		if dep.DBTX == nil || dep.Sessions == nil {
			return "", fmt.Errorf("transfers codec decode %s: missing dbtx or session cache", field)
		}
		var ct string
		if err := json.Unmarshal(raw, &ct); err != nil {
			return "", fmt.Errorf("unmarshal ciphertext for %s: %w", field, err)
		}
		key, err := keyStore.GetActiveKey(ctx, dep.DBTX, EncryptionScopeBankDetails, pe.StreamID)
		if errors.Is(err, encryption.ErrKeyNotFound) {
			destroyed, checkErr := keyStore.IsDestroyed(ctx, dep.DBTX, EncryptionScopeBankDetails, pe.StreamID)
			if checkErr != nil {
				return "", checkErr
			}
			if destroyed {
				return "", nil
			}
			return "", fmt.Errorf("active DEK missing for non-destroyed transfer %s: %w", pe.StreamID, err)
		}
		if err != nil {
			return "", err
		}
		aad, err := messaging.BuildAAD(pe.StreamID, "TransferInitiated:"+field, BoundedContextName)
		if err != nil {
			return "", err
		}
		sess, err := dep.Sessions.Open(ctx, key)
		if err != nil {
			return "", err
		}
		return sess.DecryptString(ct, aad)
	}

	inner, err := NewCodec(
		CustomCodecs[CodecDeps]{
			TransferInitiatedV1DestinationAccountNumber: FieldCodec[CodecDeps, eventsv1.TransferInitiated, string]{
				Encode: func(ctx context.Context, dep CodecDeps, _, streamID string, _ eventsv1.TransferInitiated, val string) (json.RawMessage, error) {
					return encodeString(ctx, dep, streamID, "destination_account_number", val)
				},
				Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
					return decodeString(ctx, dep, pe, "destination_account_number", raw)
				},
			},
			TransferInitiatedV1DestinationRoutingNumber: FieldCodec[CodecDeps, eventsv1.TransferInitiated, string]{
				Encode: func(ctx context.Context, dep CodecDeps, _, streamID string, _ eventsv1.TransferInitiated, val string) (json.RawMessage, error) {
					return encodeString(ctx, dep, streamID, "destination_routing_number", val)
				},
				Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
					return decodeString(ctx, dep, pe, "destination_routing_number", raw)
				},
			},
			TransferInitiatedV2DestinationAccountNumber: FieldCodec[CodecDeps, eventsv2.TransferInitiated, string]{
				Encode: func(ctx context.Context, dep CodecDeps, _, streamID string, _ eventsv2.TransferInitiated, val string) (json.RawMessage, error) {
					return encodeString(ctx, dep, streamID, "destination_account_number", val)
				},
				Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
					return decodeString(ctx, dep, pe, "destination_account_number", raw)
				},
			},
			TransferInitiatedV2DestinationRoutingNumber: FieldCodec[CodecDeps, eventsv2.TransferInitiated, string]{
				Encode: func(ctx context.Context, dep CodecDeps, _, streamID string, _ eventsv2.TransferInitiated, val string) (json.RawMessage, error) {
					return encodeString(ctx, dep, streamID, "destination_routing_number", val)
				},
				Decode: func(ctx context.Context, dep CodecDeps, pe store.PersistedEvent, raw json.RawMessage) (string, error) {
					return decodeString(ctx, dep, pe, "destination_routing_number", raw)
				},
			},
		},
		Upcasters{
			TransferInitiatedV1ToV2: func(old eventsv1.TransferInitiated) (eventsv2.TransferInitiated, error) {
				return eventsv2.UpcastTransferInitiatedV1ToV2(old), nil
			},
		},
	)
	if err != nil {
		return nil, err
	}

	return &TransferEventCodec{
		inner:    inner,
		env:      env,
		keyStore: keyStore,
	}, nil
}

// Encode serializes domain events using a stack-scoped DEK SessionCache.
func (c *TransferEventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := NewSessionCache(c.env)
	defer sessions.Close()
	dep := CodecDeps{DBTX: db, Sessions: sessions}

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

// Decode deserializes a batch of persisted events using a stack-scoped DEK SessionCache.
// Decryption runs prior to v1->v2 upcasting.
func (c *TransferEventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := NewSessionCache(c.env)
	defer sessions.Close()
	dep := CodecDeps{DBTX: db, Sessions: sessions}

	out := make([]any, 0, len(events))
	for i := range events {
		ev, err := c.inner.Decode(ctx, dep, events[i])
		if err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	return out, nil
}

// DecodeOne deserializes a single persisted event with full DEK decryption (or redaction if erased).
//
//nolint:gocritic // hugeParam: matches store.PersistedEvent value contract.
func (c *TransferEventCodec) DecodeOne(ctx context.Context, db cqrspostgres.DBTX, pe store.PersistedEvent) (any, error) {
	sessions := NewSessionCache(c.env)
	defer sessions.Close()
	return c.inner.Decode(ctx, CodecDeps{DBTX: db, Sessions: sessions}, pe)
}

// DecodeRedacted deserializes a persisted event (v1 or v2) without touching the keystore or KMS.
// Used by non-PII inline projections such as transfer_summaries.
//
//nolint:gocritic // hugeParam: matches store.PersistedEvent value contract.
func (c *TransferEventCodec) DecodeRedacted(ctx context.Context, pe store.PersistedEvent) (any, error) {
	return c.inner.Decode(ctx, CodecDeps{Redact: true}, pe)
}
