package domain

import eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"

// ExpenseApprovedContract carries the outbound integration payload for an approved expense.
type ExpenseApprovedContract struct {
	ExpenseID   string
	SubmitterID string
	ApproverID  string
	AmountCents int64
	Currency    string
	CostCenter  string
	ApprovedAt  string
}

// ExpenseApprovedPolicy maps ExpenseApproved domain events to the immutable outbound contract.
type ExpenseApprovedPolicy struct{}

// OnExpenseApproved translates the settled event into outbound contract fields.
func (ExpenseApprovedPolicy) OnExpenseApproved(event eventsv2.ExpenseApproved) ExpenseApprovedContract {
	event = event.WithDefaults()
	return ExpenseApprovedContract{
		ExpenseID:   event.ExpenseID,
		SubmitterID: event.SubmitterID,
		ApproverID:  event.ApproverID,
		AmountCents: event.AmountCents,
		Currency:    event.Currency,
		CostCenter:  event.CostCenter,
		ApprovedAt:  event.ApprovedAt,
	}
}
