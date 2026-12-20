package persistence

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain"
)

// ProjectionWriter updates read-model state inside the caller's write transaction.
type ProjectionWriter interface {
	Apply(ctx context.Context, tx pgx.Tx, state domain.LoanCopy, events []domain.Event) error
}

// EventSink writes outbound integration messages inside the caller's write transaction.
type EventSink interface {
	Publish(ctx context.Context, tx pgx.Tx, aggregateID string, events []domain.Event) error
}
