package cqrs

import (
	"context"
	"errors"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/public"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
)

func getLoanQuery(deps Dependencies) func(context.Context, publicqueries.GetLoan) (publicqueries.LoanView, error) {
	return func(ctx context.Context, q publicqueries.GetLoan) (publicqueries.LoanView, error) {
		state, err := deps.Store.GetLoan(ctx, q.LoanID)
		if errors.Is(err, cqrspersistence.ErrNotFound) {
			return publicqueries.LoanView{}, public.ErrLoanNotFound
		}
		if err != nil {
			return publicqueries.LoanView{}, err
		}
		return loanView(state), nil
	}
}
