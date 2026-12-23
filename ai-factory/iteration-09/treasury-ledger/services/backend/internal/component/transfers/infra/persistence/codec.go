package persistence

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "example.com/treasury-ledger/internal/component/transfers/domain/events/v1"
)

type transferCreatedEvent = eventsv1.TransferCreated

// EventCodec adapts the generated custom field codec to cqrspostgres.EventCodec.
type EventCodec struct {
	codec *Codec[EncryptionDeps]
	keys  *encryptionpostgres.Store
	env   *envelope.Envelope
}

// NewEventCodec constructs an encrypted event codec for transfer events.
func NewEventCodec(keys *encryptionpostgres.Store, env *envelope.Envelope) (*EventCodec, error) {
	codec, err := NewCodec(newTransferCustomCodecs())
	if err != nil {
		return nil, err
	}
	return &EventCodec{codec: codec, keys: keys, env: env}, nil
}

// Encode implements cqrspostgres.EventCodec.
func (c *EventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	sessions := NewSessionCache(c.env)
	defer sessions.Close()
	dep := EncryptionDeps{DB: db, Keys: c.keys, Env: c.env, Scope: EncryptionScope, Sessions: sessions}
	out := make([]store.Event, 0, len(events))
	for i, event := range events {
		encoded, err := c.codec.Encode(ctx, dep, streamType, streamID, event)
		if err != nil {
			return nil, fmt.Errorf("encode transfer event %d: %w", i, err)
		}
		out = append(out, encoded)
	}
	return out, nil
}

// Decode implements cqrspostgres.EventCodec.
func (c *EventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	sessions := NewSessionCache(c.env)
	defer sessions.Close()
	dep := EncryptionDeps{DB: db, Keys: c.keys, Env: c.env, Scope: EncryptionScope, Sessions: sessions}
	out := make([]any, 0, len(events))
	for i, event := range events {
		decoded, err := c.codec.Decode(ctx, dep, event)
		if err != nil {
			return nil, fmt.Errorf("decode transfer event %d: %w", i, err)
		}
		out = append(out, decoded)
	}
	return out, nil
}
