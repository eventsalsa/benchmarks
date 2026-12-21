package cqrs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	eventsalsa "eventsalsa.dev/cqrs"
	persist "eventsalsa.dev/cqrs/persistence"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
	persistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	projections "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/projections"
)

// NewCopyAdapter composes the Copy StateRepository, inline copy_catalog
// projection, and transactional outbox writer inside one explicit pgx.Tx.
func NewCopyAdapter(pool *pgxpool.Pool, outbox persistence.OutboxWriter) persist.Adapter[domain.CopyState, eventsv1.Event] {
	return persist.NewAdapter(func(ctx context.Context, id string, decide func(state domain.CopyState) ([]eventsv1.Event, error)) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			repo := persistence.NewCopyStateRepository(tx)
			state, version, err := repo.Load(ctx, id)
			if errors.Is(err, persist.ErrNotFound) {
				state = domain.InitialCopy(id)
				version = 0
			} else if err != nil {
				return err
			}
			events, err := decide(state)
			if err != nil {
				return err
			}
			if len(events) == 0 {
				return nil
			}
			nextState := state
			for _, event := range events {
				nextState = domain.EvolveCopy(nextState, event)
			}
			if err := repo.Save(ctx, id, version, nextState); err != nil {
				return err
			}
			if err := projections.UpsertCopyCatalog(ctx, tx, nextState, catalogUpdatedAt(events)); err != nil {
				return err
			}
			return stageEvents(ctx, tx, outbox, events)
		})
	})
}

// NewPatronAccountAdapter composes the PatronAccount StateRepository and
// transactional outbox writer inside one explicit pgx.Tx.
func NewPatronAccountAdapter(pool *pgxpool.Pool, outbox persistence.OutboxWriter) persist.Adapter[domain.PatronAccountState, eventsv1.Event] {
	return persist.NewAdapter(func(ctx context.Context, id string, decide func(state domain.PatronAccountState) ([]eventsv1.Event, error)) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			repo := persistence.NewPatronAccountRepository(tx)
			state, version, err := repo.Load(ctx, id)
			if errors.Is(err, persist.ErrNotFound) {
				state = domain.InitialPatronAccount(id)
				version = 0
			} else if err != nil {
				return err
			}
			events, err := decide(state)
			if err != nil {
				return err
			}
			if len(events) == 0 {
				return nil
			}
			nextState := state
			for _, event := range events {
				nextState = domain.EvolvePatronAccount(nextState, event)
			}
			if err := repo.Save(ctx, id, version, nextState); err != nil {
				return err
			}
			return stageEvents(ctx, tx, outbox, events)
		})
	})
}

func stageEvents(ctx context.Context, tx pgx.Tx, outbox persistence.OutboxWriter, events []eventsv1.Event) error {
	for _, event := range events {
		metadata := map[string]string{
			"event_id": uuid.NewString(),
			"trace_id": eventsalsa.TraceIDFromContext(ctx),
		}
		if err := outbox.WriteEvent(ctx, tx, event, metadata); err != nil {
			return err
		}
	}
	return nil
}

func catalogUpdatedAt(events []eventsv1.Event) time.Time {
	var raw string
	switch ev := events[len(events)-1].(type) {
	case eventsv1.CopyRegistered:
		raw = ev.RegisteredAt
	case eventsv1.CopyCheckedOut:
		raw = ev.CheckedOutAt
	case eventsv1.LoanReturned:
		raw = ev.ReturnedAt
	}
	if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return parsed.UTC()
	}
	return time.Now().UTC()
}
