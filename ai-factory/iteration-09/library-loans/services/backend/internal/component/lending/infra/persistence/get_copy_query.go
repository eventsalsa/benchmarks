package persistence

import (
	"context"

	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
)

func (s *QueryStore) GetCopy(ctx context.Context, id string) (domain.CopyState, error) {
	var state domain.CopyState
	err := s.inReadTx(ctx, func(tx pgx.Tx) error {
		var err error
		state, _, err = NewCopyRepository(tx).Load(ctx, id)
		return err
	})
	return state, err
}
