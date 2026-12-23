package cqrs

import (
	"context"
	"errors"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/public"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
)

func getPatronQuery(deps Dependencies) func(context.Context, publicqueries.GetPatron) (publicqueries.PatronView, error) {
	return func(ctx context.Context, q publicqueries.GetPatron) (publicqueries.PatronView, error) {
		state, err := deps.Store.GetPatron(ctx, q.PatronID)
		if errors.Is(err, cqrspersistence.ErrNotFound) {
			return publicqueries.PatronView{}, public.ErrPatronNotFound
		}
		if err != nil {
			return publicqueries.PatronView{}, err
		}
		return patronView(state), nil
	}
}
