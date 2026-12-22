package persistence

import (
	"context"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"
)

// QueueEraseProjection routes patient-stream PatientErased events to the queue directory projection.
// It is registered on the patient repository alongside PatientProjection so the queue scrub runs
// in the same transaction as patient erasure without projecting unrelated patient events.
type QueueEraseProjection struct {
	inner eventsalsaenc.Projection
}

// NewQueueEraseProjection constructs a patient-stream routing projection over the queue projection.
func NewQueueEraseProjection(inner eventsalsaenc.Projection) *QueueEraseProjection {
	return &QueueEraseProjection{inner: inner}
}

// Handle forwards only PatientErased events to the wrapped queue directory projection.
func (p *QueueEraseProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.StreamType != "patient" || pe.EventType != "PatientErased" {
		return nil
	}
	return p.inner.Handle(ctx, tx, pe)
}

var _ eventsalsaenc.Projection = (*QueueEraseProjection)(nil)
