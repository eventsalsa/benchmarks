package domain

import (
	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
)

// SnapshotEvery is the number of committed events between Expense snapshots.
const SnapshotEvery = 5

// Event is implemented by all versioned Expense domain events.
type Event interface {
	IsExpenseEvent()
}

// Status represents the lifecycle status of an Expense.
type Status string

const (
	StatusNone      Status = ""
	StatusSubmitted Status = "SUBMITTED"
	StatusApproved  Status = "APPROVED"
	StatusRejected  Status = "REJECTED"
)

// Expense is the aggregate state of a reimbursement expense.
type Expense struct {
	ExpenseID       string
	SubmitterID     string
	Title           string
	Currency        string
	CostCenter      string
	Status          Status
	ApproverID      string
	RejectionReason string
	Receipts        map[string]string
	AmountCents     int64
}

// Initial returns the empty state for a new Expense stream.
func Initial(_ string) Expense {
	return Expense{Status: StatusNone}
}

// Evolve folds a single domain event into the Expense state.
func Evolve(state Expense, event Event) Expense {
	switch ev := event.(type) {
	case eventsv1.ExpenseSubmitted:
		state.ExpenseID = ev.ExpenseID
		state.SubmitterID = ev.SubmitterID
		state.Title = ev.Title
		state.AmountCents = ev.AmountCents
		state.Currency = ev.Currency
		state.Status = StatusSubmitted
		return state
	case eventsv1.ReceiptAttached:
		receipts := cloneReceipts(state.Receipts)
		receipts[ev.ReceiptID] = ev.StorageKey
		state.Receipts = receipts
		return state
	case eventsv1.ExpenseApproved:
		upcasted := eventsv2.UpcastFrom(ev)
		state.Status = StatusApproved
		state.ApproverID = upcasted.ApproverID
		state.Currency = upcasted.Currency
		state.CostCenter = upcasted.CostCenter
		return state
	case eventsv2.ExpenseApproved:
		state.Status = StatusApproved
		state.ApproverID = ev.ApproverID
		state.Currency = ev.Currency
		state.CostCenter = ev.CostCenter
		return state
	case eventsv1.ExpenseRejected:
		state.Status = StatusRejected
		state.ApproverID = ev.ApproverID
		state.RejectionReason = ev.Reason
		return state
	default:
		return state
	}
}

func cloneReceipts(source map[string]string) map[string]string {
	out := make(map[string]string, len(source)+1)
	for key, value := range source {
		out[key] = value
	}
	return out
}
