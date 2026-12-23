package persistence

import (
	"context"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
)

// EventCodec adapts the generated compliance event mapping for cqrspostgres.
type EventCodec struct {
	inner cqrspostgres.EventCodec[any]
}

// NewEventCodec constructs the generated compliance event codec used by the repository and projections.
func NewEventCodec() (*EventCodec, error) {
	inner, err := cqrspostgres.NewEventMapCodec[any](
		func(event any) (eventType string, version int, payload []byte, err error) {
			return MarshalEvent(event)
		},
		func(pe store.PersistedEvent) (any, error) {
			return FromESEvent(pe)
		},
	)
	if err != nil {
		return nil, err
	}
	return &EventCodec{inner: inner}, nil
}

// Encode implements cqrspostgres.EventCodec.
func (c *EventCodec) Encode(ctx context.Context, db cqrspostgres.DBTX, streamType, streamID string, events []any) ([]store.Event, error) {
	return c.inner.Encode(ctx, db, streamType, streamID, events)
}

// Decode implements cqrspostgres.EventCodec.
func (c *EventCodec) Decode(ctx context.Context, db cqrspostgres.DBTX, events []store.PersistedEvent) ([]any, error) {
	return c.inner.Decode(ctx, db, events)
}
