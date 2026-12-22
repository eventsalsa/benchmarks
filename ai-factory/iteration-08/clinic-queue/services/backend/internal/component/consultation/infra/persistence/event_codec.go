package persistence

import (
	"context"
	"fmt"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	"clinic-queue/backend/internal/component/consultation/domain/events/v1"
)

// EventCodec implements cqrspostgres.EventCodec for consultation domain events.
type EventCodec struct {
	keys  *Keys
	codec *Codec[CodecDeps]
}

// NewEventCodec constructs the custom field codec used for encryption and decryption.
func NewEventCodec(keys *Keys) (*EventCodec, error) {
	codec, err := NewCodec[CodecDeps](newCustomCodecs(keys))
	if err != nil {
		return nil, err
	}
	return &EventCodec{keys: keys, codec: codec}, nil
}

// Encode converts domain events into encrypted store events using the active transaction DBTX.
func (c *EventCodec) Encode(
	ctx context.Context,
	db eventsalsaenc.DBTX,
	streamType, streamID string,
	events []v1.Event,
) ([]store.Event, error) {
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	dep := CodecDeps{DB: db, Keys: c.keys, Sessions: sessions}
	persisted := make([]store.Event, 0, len(events))
	for _, event := range events {
		encoded, err := c.codec.Encode(ctx, dep, streamType, streamID, event)
		if err != nil {
			return nil, err
		}
		persisted = append(persisted, encoded)
	}
	return persisted, nil
}

// Decode converts persisted events back into consultation domain events.
func (c *EventCodec) Decode(
	ctx context.Context,
	db eventsalsaenc.DBTX,
	events []store.PersistedEvent,
) ([]v1.Event, error) {
	sessions := NewSessionCache(c.keys.Envelope)
	defer sessions.Close()
	dep := CodecDeps{DB: db, Keys: c.keys, Sessions: sessions}
	decoded := make([]v1.Event, 0, len(events))
	for _, pe := range events {
		raw, err := c.codec.Decode(ctx, dep, pe)
		if err != nil {
			return nil, err
		}
		event, ok := raw.(v1.Event)
		if !ok {
			return nil, fmt.Errorf("decoded event %T does not implement consultation event", raw)
		}
		decoded = append(decoded, event)
	}
	return decoded, nil
}

// EventDecoder decrypts individual persisted events for inline projections.
type EventDecoder struct {
	codec    *Codec[CodecDeps]
	dep      CodecDeps
	sessions *SessionCache
}

// NewEventDecoder opens a scoped decoder against db that must be closed by the caller.
func NewEventDecoder(keys *Keys, db eventsalsaenc.DBTX) (*EventDecoder, error) {
	codec, err := NewCodec[CodecDeps](newCustomCodecs(keys))
	if err != nil {
		return nil, err
	}
	sessions := NewSessionCache(keys.Envelope)
	return &EventDecoder{
		codec:    codec,
		dep:      CodecDeps{DB: db, Keys: keys, Sessions: sessions},
		sessions: sessions,
	}, nil
}

// Decode converts one persisted event into its concrete consultation event type.
func (d *EventDecoder) Decode(ctx context.Context, pe store.PersistedEvent) (v1.Event, error) {
	raw, err := d.codec.Decode(ctx, d.dep, pe)
	if err != nil {
		return nil, err
	}
	event, ok := raw.(v1.Event)
	if !ok {
		return nil, fmt.Errorf("decoded event %T does not implement consultation event", raw)
	}
	return event, nil
}

// Close scrubs every cached session opened by this decoder.
func (d *EventDecoder) Close() {
	d.sessions.Close()
}

var _ eventsalsaenc.EventCodec[v1.Event] = (*EventCodec)(nil)
