package persistence

import (
	"context"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"github.com/jackc/pgx/v5"
)

// EventOutbox writes policy-driving domain events and published contracts inside the aggregate transaction.
type EventOutbox interface {
	EnqueueEvents(ctx context.Context, tx pgx.Tx, events []eventsv1.Event) error
}

// NoopEventOutbox discards all events; useful when constructing isolated adapters.
type NoopEventOutbox struct{}

func (NoopEventOutbox) EnqueueEvents(context.Context, pgx.Tx, []eventsv1.Event) error {
	return nil
}
