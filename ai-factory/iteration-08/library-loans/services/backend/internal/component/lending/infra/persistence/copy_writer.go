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

// CopyWriter executes Copy aggregate decisions and side effects in one transaction.
type CopyWriter struct {
	pool    *pgxpool.Pool
	effects []CopyEventEffect
	newID   func() string
}

// NewCopyWriter creates a CopyWriter with the provided transactional effects.
func NewCopyWriter(pool *pgxpool.Pool, effects ...CopyEventEffect) *CopyWriter {
	return &CopyWriter{
		pool:    pool,
		effects: append([]CopyEventEffect(nil), effects...),
		newID:   uuid.NewString,
	}
}

// Adapter returns the persistence adapter used by command handlers.
func (w *CopyWriter) Adapter() cqrspersistence.Adapter[domain.Copy, domain.CopyEvent] {
	return cqrspersistence.NewAdapter(w.execute)
}

func (w *CopyWriter) execute(ctx context.Context, id string, decide func(domain.Copy) ([]domain.CopyEvent, error)) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		repo := NewCopyRepository(tx)
		state, version, err := repo.Load(ctx, id)
		if err != nil {
			if !errors.Is(err, cqrspersistence.ErrNotFound) {
				return err
			}
			state = domain.InitialCopy(id)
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
				if err := effect.ApplyCopyEvent(ctx, tx, eventID, event); err != nil {
					return err
				}
			}
			next = domain.EvolveCopy(next, event)
		}
		return repo.Save(ctx, id, version, next)
	})
}
