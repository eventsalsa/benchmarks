package persistence

import (
	"context"

	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
)

func (s *QueryStore) GetPatron(ctx context.Context, id string) (domain.PatronState, error) {
	var state domain.PatronState
	err := s.inReadTx(ctx, func(tx pgx.Tx) error {
		var err error
		state, _, err = NewPatronRepository(tx, s.crypto).LoadWithContact(ctx, id)
		return err
	})
	return state, err
}
