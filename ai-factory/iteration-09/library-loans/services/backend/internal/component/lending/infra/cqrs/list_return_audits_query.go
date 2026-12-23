package cqrs

import (
	"context"

	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
)

func listReturnAuditsQuery(deps Dependencies) func(context.Context, publicqueries.ListReturnAudits) (publicqueries.ReturnAuditListView, error) {
	return func(ctx context.Context, q publicqueries.ListReturnAudits) (publicqueries.ReturnAuditListView, error) {
		states, err := deps.Store.ListReturnAudits(ctx, q.LoanID)
		if err != nil {
			return publicqueries.ReturnAuditListView{}, err
		}
		items := make([]publicqueries.ReturnAuditView, 0, len(states))
		for _, state := range states {
			items = append(items, publicqueries.ReturnAuditView{
				LoanID:       state.ID,
				CopyID:       state.CopyID,
				PatronID:     state.PatronID,
				ReturnedAt:   state.ReturnedAt,
				Condition:    state.Condition,
				OverdueDays:  state.OverdueDays,
				LateFeeCents: state.LateFeeCents,
			})
		}
		return publicqueries.ReturnAuditListView{Items: items}, nil
	}
}
