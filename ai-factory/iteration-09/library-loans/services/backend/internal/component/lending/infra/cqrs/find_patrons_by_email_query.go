package cqrs

import (
	"context"

	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
)

func findPatronsByEmailQuery(deps Dependencies) func(context.Context, publicqueries.FindPatronsByEmail) (publicqueries.PatronListView, error) {
	return func(ctx context.Context, q publicqueries.FindPatronsByEmail) (publicqueries.PatronListView, error) {
		states, err := deps.Store.FindPatronsByEmail(ctx, q.Email)
		if err != nil {
			return publicqueries.PatronListView{}, err
		}
		items := make([]publicqueries.PatronView, 0, len(states))
		for _, state := range states {
			items = append(items, patronView(state))
		}
		return publicqueries.PatronListView{Items: items}, nil
	}
}
