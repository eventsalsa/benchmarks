package persistence

import (
	"context"

	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
)

func (s *QueryStore) GetLoan(ctx context.Context, id string) (domain.LoanState, error) {
	var state domain.LoanState
	err := s.inReadTx(ctx, func(tx pgx.Tx) error {
		var err error
		state, _, err = NewLoanRepository(tx).Load(ctx, id)
		return err
	})
	return state, err
}
