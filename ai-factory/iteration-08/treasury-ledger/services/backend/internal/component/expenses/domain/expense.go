package domain

import (
	"slices"

	eventsv1 "treasury-ledger/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/expenses/domain/events/v2"
)

// ExpenseStatus is the lifecycle status of an expense.
type ExpenseStatus string

const (
	ExpenseStatusSubmitted ExpenseStatus = "submitted"
	ExpenseStatusApproved  ExpenseStatus = "approved"
	ExpenseStatusRejected  ExpenseStatus = "rejected"
)

// Expense is the aggregate state of an employee expense claim.
type Expense struct {
	ID           string        `json:"id"`
	SubmitterID  string        `json:"submitter_id"`
	AmountCents  int64         `json:"amount_cents"`
	Description  string        `json:"description"`
	Status       ExpenseStatus `json:"status"`
	Receipts     []string      `json:"receipts"`
	ApproverID   string        `json:"approver_id"`
	Currency     string        `json:"currency"`
	CostCenter   string        `json:"cost_center"`
	RejectReason string        `json:"reject_reason"`
}

// InitialExpense returns the empty state for a new expense stream.
func InitialExpense(id string) Expense {
	return Expense{ID: id, Receipts: []string{}}
}

// EvolveExpense applies a single domain event to the expense state.
func EvolveExpense(state Expense, event any) Expense {
	switch ev := event.(type) {
	case eventsv1.ExpenseSubmitted:
		state.ID = ev.ExpenseID
		state.SubmitterID = ev.SubmitterID
		state.AmountCents = ev.AmountCents
		state.Description = ev.Description
		state.Status = ExpenseStatusSubmitted
	case eventsv1.ReceiptAttached:
		if !slices.Contains(state.Receipts, ev.ReceiptID) {
			state.Receipts = append(state.Receipts, ev.ReceiptID)
		}
	case eventsv1.ExpenseApproved:
		state.Status = ExpenseStatusApproved
		state.ApproverID = ev.ApproverID
		state.Currency = eventsv2.DefaultCurrency
		state.CostCenter = eventsv2.DefaultCostCenter
	case eventsv2.ExpenseApproved:
		ev = ev.WithDefaults()
		state.Status = ExpenseStatusApproved
		state.ApproverID = ev.ApproverID
		state.Currency = ev.Currency
		state.CostCenter = ev.CostCenter
	case eventsv1.ExpenseRejected:
		state.Status = ExpenseStatusRejected
		state.ApproverID = ev.ApproverID
		state.RejectReason = ev.Reason
	}
	return state
}

func (e Expense) isSubmitted() bool {
	return e.Status == ExpenseStatusSubmitted
}

func (e Expense) isFinalized() bool {
	return e.Status == ExpenseStatusApproved || e.Status == ExpenseStatusRejected
}

func (e Expense) hasReceipt(receiptID string) bool {
	return slices.Contains(e.Receipts, receiptID)
}
