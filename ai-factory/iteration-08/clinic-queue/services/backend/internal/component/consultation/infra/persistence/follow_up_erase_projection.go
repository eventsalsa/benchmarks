package persistence

import (
	"context"

	eventsalsaenc "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"
)

// FollowUpEraseProjection routes consultation-stream PatientRecordsErased events to the follow-up
// directory projection. It is registered on the consultation repository alongside
// ConsultationProjection so follow-up scrubbing runs in the same erasure transaction without
// projecting unrelated consultation events.
type FollowUpEraseProjection struct {
	inner eventsalsaenc.Projection
}

// NewFollowUpEraseProjection constructs a consultation-stream routing projection over the follow-up projection.
func NewFollowUpEraseProjection(inner eventsalsaenc.Projection) *FollowUpEraseProjection {
	return &FollowUpEraseProjection{inner: inner}
}

// Handle forwards only PatientRecordsErased events to the wrapped follow-up directory projection.
func (p *FollowUpEraseProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.StreamType != "consultation" || pe.EventType != "PatientRecordsErased" {
		return nil
	}
	return p.inner.Handle(ctx, tx, pe)
}

var _ eventsalsaenc.Projection = (*FollowUpEraseProjection)(nil)
