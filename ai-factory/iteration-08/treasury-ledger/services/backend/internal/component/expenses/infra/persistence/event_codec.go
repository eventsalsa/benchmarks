package persistence

import (
	"context"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
)

// upcastingCodec lifts historical v1 events to v2 after generated mapping decode.
type upcastingCodec struct {
	inner cqrspostgres.EventCodec[any]
}

func newUpcastingCodec(inner cqrspostgres.EventCodec[any]) cqrspostgres.EventCodec[any] {
	return upcastingCodec{inner: inner}
}

func (c upcastingCodec) Encode(
	ctx context.Context,
	db cqrspostgres.DBTX,
	streamType, streamID string,
	events []any,
) ([]store.Event, error) {
	return c.inner.Encode(ctx, db, streamType, streamID, events)
}

func (c upcastingCodec) Decode(
	ctx context.Context,
	db cqrspostgres.DBTX,
	events []store.PersistedEvent,
) ([]any, error) {
	decoded, err := c.inner.Decode(ctx, db, events)
	if err != nil {
		return nil, err
	}
	for i, event := range decoded {
		switch ev := event.(type) {
		case eventsv1.ExpenseApproved:
			upcasted, err := (eventsv2.ExpenseApproved{}).UpcastFrom(ev)
			if err != nil {
				return nil, err
			}
			decoded[i] = upcasted
		case eventsv2.ExpenseApproved:
			decoded[i] = ev.WithDefaults()
		}
	}
	return decoded, nil
}
