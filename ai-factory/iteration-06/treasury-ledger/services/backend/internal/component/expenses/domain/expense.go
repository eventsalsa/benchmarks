package domain

import (
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain/events/v2"
)

type Status string

const (
	StatusSubmitted Status = "Submitted"
	StatusApproved  Status = "Approved"
	StatusRejected  Status = "Rejected"
)

// Event is the union of domain events applicable to the Expense aggregate.
type Event = any

type Receipt struct {
	ReceiptID  string
	Filename   string
	AttachedAt string
}

type Expense struct {
	ID             string
	Status         Status
	EmployeeID     string
	AmountCents    int64
	Currency       string
	Description    string
	SubmittedAt    string
	Receipts       []Receipt
	ApproverID     string
	CostCenter     string
	ApprovedAt     string
	RejectedReason string
	RejectedAt     string
}

// SnapshotEvery is the aggregate snapshot cadence in committed events.
const SnapshotEvery = 5

// Decider bundles the pure Initial and Evolve functions for the Expense aggregate.
type Decider struct {
	Initial func(id string) Expense
	Evolve  func(state Expense, event Event) Expense
}

// NewDecider returns the Expense decider used by persistence adapters.
func NewDecider() Decider {
	return Decider{Initial: Initial, Evolve: Evolve}
}

// Initial returns the uninitialized state for an expense stream.
func Initial(id string) Expense {
	return Expense{ID: id}
}

// Evolve folds a single domain event into the expense state.
func Evolve(state Expense, event Event) Expense {
	switch e := event.(type) {
	case eventsv1.ExpenseSubmitted:
		state.ID = e.ExpenseID
		state.Status = StatusSubmitted
		state.EmployeeID = e.EmployeeID
		state.AmountCents = e.AmountCents
		state.Currency = e.Currency
		state.Description = e.Description
		state.SubmittedAt = e.SubmittedAt
	case *eventsv1.ExpenseSubmitted:
		if e != nil {
			return Evolve(state, *e)
		}
	case eventsv1.ExpenseReceiptAttached:
		receipts := append([]Receipt(nil), state.Receipts...)
		state.Receipts = append(receipts, Receipt{
			ReceiptID:  e.ReceiptID,
			Filename:   e.Filename,
			AttachedAt: e.AttachedAt,
		})
	case *eventsv1.ExpenseReceiptAttached:
		if e != nil {
			return Evolve(state, *e)
		}
	case eventsv2.ExpenseApproved:
		state.Status = StatusApproved
		state.ApproverID = e.ApproverID
		state.Currency = eventsv2.DefaultCurrency(e.Currency)
		state.CostCenter = eventsv2.DefaultCostCenter(e.CostCenter)
		state.ApprovedAt = e.ApprovedAt
	case *eventsv2.ExpenseApproved:
		if e != nil {
			return Evolve(state, *e)
		}
	case eventsv1.ExpenseApproved:
		state.Status = StatusApproved
		state.ApproverID = e.ApproverID
		state.Currency = eventsv2.DefaultCurrency(e.Currency)
		state.CostCenter = eventsv2.DefaultCostCenter("")
		state.ApprovedAt = e.ApprovedAt
	case *eventsv1.ExpenseApproved:
		if e != nil {
			return Evolve(state, *e)
		}
	case eventsv1.ExpenseRejected:
		state.Status = StatusRejected
		state.ApproverID = e.ApproverID
		state.RejectedReason = e.Reason
		state.RejectedAt = e.RejectedAt
	case *eventsv1.ExpenseRejected:
		if e != nil {
			return Evolve(state, *e)
		}
	}
	return state
}
