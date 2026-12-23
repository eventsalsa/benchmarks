package cqrs

import (
	"context"
	"errors"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/public"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
)

func getCopyQuery(deps Dependencies) func(context.Context, publicqueries.GetCopy) (publicqueries.CopyView, error) {
	return func(ctx context.Context, q publicqueries.GetCopy) (publicqueries.CopyView, error) {
		state, err := deps.Store.GetCopy(ctx, q.CopyID)
		if errors.Is(err, cqrspersistence.ErrNotFound) {
			return publicqueries.CopyView{}, public.ErrCopyNotFound
		}
		if err != nil {
			return publicqueries.CopyView{}, err
		}
		return publicqueries.CopyView{
			CopyID:  state.ID,
			Title:   state.Title,
			ISBN:    state.ISBN,
			Status:  string(state.Status),
			AddedAt: state.AddedAt,
		}, nil
	}
}
