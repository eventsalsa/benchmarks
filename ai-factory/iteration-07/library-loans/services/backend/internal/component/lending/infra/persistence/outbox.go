package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// OutboxWriter stages domain events in the transactional outbox inside the
// caller's explicit pgx.Tx.
type OutboxWriter interface {
	WriteEvent(ctx context.Context, tx pgx.Tx, event eventsv1.Event, metadata map[string]string) error
}
