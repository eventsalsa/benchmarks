package persistence

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
)

// LateFeeWriter executes LateFee aggregate decisions and side effects in one transaction.
type LateFeeWriter struct {
	pool    *pgxpool.Pool
	effects []LateFeeEventEffect
	newID   func() string
}

// NewLateFeeWriter creates a LateFeeWriter with the provided transactional effects.
func NewLateFeeWriter(pool *pgxpool.Pool, effects ...LateFeeEventEffect) *LateFeeWriter {
	return &LateFeeWriter{
		pool:    pool,
		effects: append([]LateFeeEventEffect(nil), effects...),
		newID:   uuid.NewString,
	}
}

// Adapter returns the persistence adapter used by command handlers.
func (w *LateFeeWriter) Adapter() cqrspersistence.Adapter[domain.LateFee, domain.LateFeeEvent] {
	return cqrspersistence.NewAdapter(w.execute)
}

func (w *LateFeeWriter) execute(ctx context.Context, id string, decide func(domain.LateFee) ([]domain.LateFeeEvent, error)) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		repo := NewLateFeeRepository(tx)
		state, version, err := repo.Load(ctx, id)
		if err != nil {
			if !errors.Is(err, cqrspersistence.ErrNotFound) {
				return err
			}
			state = domain.InitialLateFee(id)
			version = 0
		}
		events, err := decide(state)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			return nil
		}

		next := state
		for _, event := range events {
			eventID := w.newID()
			for _, effect := range w.effects {
				if err := effect.ApplyLateFeeEvent(ctx, tx, eventID, event); err != nil {
					return err
				}
			}
			next = domain.EvolveLateFee(next, event)
		}
		return repo.Save(ctx, id, version, next)
	})
}
