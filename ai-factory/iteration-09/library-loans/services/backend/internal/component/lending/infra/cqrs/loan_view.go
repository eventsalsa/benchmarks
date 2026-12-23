package cqrs

import (
	"example.com/library-lending/backend/internal/component/lending/domain"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
)

func loanView(state domain.LoanState) publicqueries.LoanView {
	view := publicqueries.LoanView{
		LoanID:       state.ID,
		CopyID:       state.CopyID,
		PatronID:     state.PatronID,
		Status:       string(state.Status),
		CheckedOutAt: state.CheckedOutAt,
		DueAt:        state.DueAt,
	}
	if state.Status == domain.LoanStatusReturned {
		returnedAt := state.ReturnedAt
		condition := state.Condition
		overdueDays := state.OverdueDays
		lateFeeCents := state.LateFeeCents
		view.ReturnedAt = &returnedAt
		view.Condition = condition
		view.OverdueDays = &overdueDays
		view.LateFeeCents = &lateFeeCents
	}
	return view
}
