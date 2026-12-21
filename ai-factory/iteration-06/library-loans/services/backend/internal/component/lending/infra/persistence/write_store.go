package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
)

type WriteStore struct {
	pool    *pgxpool.Pool
	outbox  OutboxWriter
	decider domain.Decider
}

func NewWriteStore(pool *pgxpool.Pool, outbox OutboxWriter) *WriteStore {
	return &WriteStore{
		pool:    pool,
		outbox:  outbox,
		decider: domain.Decider{},
	}
}

func (s *WriteStore) Adapter() cqrspersistence.Adapter[domain.Copy, domain.Event] {
	return cqrspersistence.NewAdapter[domain.Copy, domain.Event](s.execute)
}

func (s *WriteStore) execute(
	ctx context.Context,
	id string,
	decide func(state domain.Copy) ([]domain.Event, error),
) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		repo := NewCopyRepository(tx)
		state, version, err := repo.Load(ctx, id)
		if errors.Is(err, cqrspersistence.ErrNotFound) {
			state = s.decider.Initial(id)
			version = 0
			err = nil
		}
		if err != nil {
			return err
		}

		emitted, err := decide(state)
		if err != nil {
			return err
		}
		if len(emitted) == 0 {
			return nil
		}

		next := state
		for _, event := range emitted {
			next = s.decider.Evolve(next, event)
		}
		next.Version = version + 1
		if err := repo.Save(ctx, id, version, next); err != nil {
			return err
		}
		return s.outbox.Enqueue(ctx, tx, next, emitted)
	})
}
