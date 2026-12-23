package persistence

import (
	"context"
	"errors"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
)

func (s *QueryStore) FindPatronsByEmail(ctx context.Context, email string) ([]domain.PatronState, error) {
	var patrons []domain.PatronState
	err := s.inReadTx(ctx, func(tx pgx.Tx) error {
		state, _, err := NewPatronRepository(tx, s.crypto).LoadByEmail(ctx, email)
		if errors.Is(err, cqrspersistence.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		patrons = append(patrons, state)
		return nil
	})
	return patrons, err
}
