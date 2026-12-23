package persistence

import (
	"context"

	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
)

func (s *QueryStore) GetLateFee(ctx context.Context, id string) (domain.LateFeeState, error) {
	var state domain.LateFeeState
	err := s.inReadTx(ctx, func(tx pgx.Tx) error {
		var err error
		state, _, err = NewLateFeeRepository(tx).Load(ctx, id)
		return err
	})
	return state, err
}
