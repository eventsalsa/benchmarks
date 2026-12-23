package cqrs

import (
	"context"
	"errors"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/public"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
)

func getLateFeeQuery(deps Dependencies) func(context.Context, publicqueries.GetLateFee) (publicqueries.LateFeeView, error) {
	return func(ctx context.Context, q publicqueries.GetLateFee) (publicqueries.LateFeeView, error) {
		state, err := deps.Store.GetLateFee(ctx, q.LoanID)
		if errors.Is(err, cqrspersistence.ErrNotFound) {
			return publicqueries.LateFeeView{}, public.ErrLateFeeNotFound
		}
		if err != nil {
			return publicqueries.LateFeeView{}, err
		}
		return publicqueries.LateFeeView{
			LoanID:      state.ID,
			PatronID:    state.PatronID,
			AmountCents: state.AmountCents,
			OverdueDays: state.OverdueDays,
			AssessedAt:  state.AssessedAt,
		}, nil
	}
}
