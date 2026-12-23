package persistence

import (
	"context"
	"errors"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// StateAdapterConfig configures a state-based aggregate adapter inside one pgx transaction.
type StateAdapterConfig[S any] struct {
	Pool       *pgxpool.Pool
	NewRepo    func(tx pgx.Tx) cqrspersistence.StateRepository[S]
	Initial    func(id string) S
	Evolve     func(state S, event eventsv1.Event) S
	Precheck   func(ctx context.Context, tx pgx.Tx, id string) error
	AfterSave  func(ctx context.Context, tx pgx.Tx, id string, events []eventsv1.Event) error
	PostCommit func(ctx context.Context, events []eventsv1.Event)
	Outbox     EventOutbox
}

// NewStateAdapter builds a persistence.Adapter that loads state, decides, folds events,
// saves with optimistic concurrency, applies same-transaction steps, and enqueues outbox rows.
func NewStateAdapter[S any](cfg StateAdapterConfig[S]) cqrspersistence.Adapter[S, eventsv1.Event] {
	return cqrspersistence.NewAdapter(func(ctx context.Context, id string, decide func(state S) ([]eventsv1.Event, error)) error {
		var committed []eventsv1.Event
		err := pgx.BeginFunc(ctx, cfg.Pool, func(tx pgx.Tx) error {
			if cfg.Precheck != nil {
				if err := cfg.Precheck(ctx, tx, id); err != nil {
					return err
				}
			}
			repo := cfg.NewRepo(tx)
			state, version, err := repo.Load(ctx, id)
			if errors.Is(err, cqrspersistence.ErrNotFound) {
				state = cfg.Initial(id)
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
			next := state
			for _, ev := range events {
				next = cfg.Evolve(next, ev)
			}
			if err := repo.Save(ctx, id, version, next); err != nil {
				return err
			}
			if cfg.AfterSave != nil {
				if err := cfg.AfterSave(ctx, tx, id, events); err != nil {
					return err
				}
			}
			if cfg.Outbox != nil {
				if err := cfg.Outbox.EnqueueEvents(ctx, tx, events); err != nil {
					return err
				}
			}
			committed = events
			return nil
		})
		if err != nil {
			return err
		}
		if len(committed) > 0 && cfg.PostCommit != nil {
			cfg.PostCommit(ctx, committed)
		}
		return nil
	})
}

func mapDBError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return err
}
