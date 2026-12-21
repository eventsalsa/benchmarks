package cqrs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	eventsalsa "eventsalsa.dev/cqrs"
	"eventsalsa.dev/cqrs/command"
	persist "eventsalsa.dev/cqrs/persistence"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
	persistence "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/persistence"
	projections "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/projections"
	commandsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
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

// NewCopyCheckoutAdapter executes CheckoutCopy in one explicit pgx.Tx with a
// same-transaction ready reservation lookup from reservation_queue.
func NewCopyCheckoutAdapter(pool *pgxpool.Pool, outbox persistence.OutboxWriter) command.Handler[commandsv1.CheckoutCopy] {
	return command.Func[commandsv1.CheckoutCopy](func(ctx context.Context, cmd commandsv1.CheckoutCopy) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			repo := persistence.NewCopyStateRepository(tx)
			state, version, err := repo.Load(ctx, cmd.CopyID)
			if errors.Is(err, persist.ErrNotFound) {
				state = domain.InitialCopy(cmd.CopyID)
				version = 0
			} else if err != nil {
				return err
			}
			readyHold, err := persistence.LookupReadyReservation(ctx, tx, cmd.CopyID)
			if err != nil {
				return err
			}
			events, err := domain.DecideCheckoutCopy(state, domain.CheckoutCopy{
				CopyID:        cmd.CopyID,
				LoanID:        cmd.LoanID,
				PatronID:      cmd.PatronID,
				ReservationID: cmd.ReservationID,
				LoanDays:      cmd.LoanDays,
				CheckedOutAt:  cmd.CheckedOutAt,
			}, readyHold)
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
			if err := repo.Save(ctx, cmd.CopyID, version, nextState); err != nil {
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

// NewReservationQueueAdapter composes the ReservationQueue StateRepository,
// inline reservation_queue projection, and transactional outbox writer inside
// one explicit pgx.Tx.
func NewReservationQueueAdapter(pool *pgxpool.Pool, outbox persistence.OutboxWriter) persist.Adapter[domain.ReservationQueueState, eventsv1.Event] {
	return persist.NewAdapter(func(ctx context.Context, id string, decide func(state domain.ReservationQueueState) ([]eventsv1.Event, error)) error {
		return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			repo := persistence.NewReservationQueueRepository(tx)
			state, version, err := repo.Load(ctx, id)
			if errors.Is(err, persist.ErrNotFound) {
				state = domain.InitialReservationQueue(id)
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
				nextState = domain.EvolveQueue(nextState, event)
			}
			if err := repo.Save(ctx, id, version, nextState); err != nil {
				return err
			}
			if err := projections.SyncReservationQueue(ctx, tx, nextState, reservationUpdatedAt(events)); err != nil {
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
	for _, event := range events {
		switch ev := event.(type) {
		case eventsv1.CopyRegistered:
			raw = ev.RegisteredAt
		case eventsv1.CopyCheckedOut:
			raw = ev.CheckedOutAt
		case eventsv1.LoanReturned:
			raw = ev.ReturnedAt
		}
	}
	if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return parsed.UTC()
	}
	return time.Now().UTC()
}

func reservationUpdatedAt(events []eventsv1.Event) time.Time {
	var raw string
	for _, event := range events {
		switch ev := event.(type) {
		case eventsv1.ReservationPlaced:
			raw = ev.PlacedAt
		case eventsv1.ReservationCancelled:
			raw = ev.CancelledAt
		case eventsv1.ReservationReady:
			raw = ev.ReadyAt
		case eventsv1.ReservationClaimed:
			raw = ev.ClaimedAt
		}
	}
	if parsed, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return parsed.UTC()
	}
	return time.Now().UTC()
}
