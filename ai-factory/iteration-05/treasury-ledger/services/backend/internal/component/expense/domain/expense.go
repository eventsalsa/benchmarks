package domain

import (
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v1"
	v2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain/events/v2"
)

const StreamType = "expense"

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
)

type ReceiptLine struct {
	LineID      string `json:"line_id"`
	Merchant    string `json:"merchant"`
	AmountCents int64  `json:"amount_cents"`
}

type State struct {
	ID                string                 `json:"id"`
	EmployeeID        string                 `json:"employee_id,omitempty"`
	Currency          string                 `json:"currency,omitempty"`
	Description       string                 `json:"description,omitempty"`
	InitialTotalCents int64                  `json:"initial_total_cents"`
	TotalCents        int64                  `json:"total_cents"`
	Status            Status                 `json:"status,omitempty"`
	Lines             map[string]ReceiptLine `json:"lines,omitempty"`
	ApproverID        string                 `json:"approver_id,omitempty"`
	ApprovedAt        time.Time              `json:"approved_at,omitempty"`
	CostCenter        string                 `json:"cost_center,omitempty"`
	RejectedBy        string                 `json:"rejected_by,omitempty"`
	RejectionReason   string                 `json:"rejection_reason,omitempty"`
	RejectedAt        time.Time              `json:"rejected_at,omitempty"`
}

func Initial(id string) State {
	return State{ID: id}
}

func (s State) Exists() bool {
	return s.Status != ""
}

func Evolve(state State, event any) State {
	switch e := event.(type) {
	case v1.ExpenseSubmitted:
		return applySubmitted(state, e)
	case *v1.ExpenseSubmitted:
		return applySubmitted(state, *e)
	case v1.ReceiptLineAdded:
		return applyReceiptLineAdded(state, e)
	case *v1.ReceiptLineAdded:
		return applyReceiptLineAdded(state, *e)
	case v1.ExpenseApproved:
		return applyApproved(state, v2.Upcast(e))
	case *v1.ExpenseApproved:
		return applyApproved(state, v2.Upcast(*e))
	case v2.ExpenseApproved:
		return applyApproved(state, e)
	case *v2.ExpenseApproved:
		return applyApproved(state, *e)
	case v1.ExpenseRejected:
		return applyRejected(state, e)
	case *v1.ExpenseRejected:
		return applyRejected(state, *e)
	default:
		return state
	}
}

func applySubmitted(state State, e v1.ExpenseSubmitted) State {
	state.ID = e.ExpenseID
	state.EmployeeID = e.EmployeeID
	state.Currency = e.Currency
	state.Description = e.Description
	state.InitialTotalCents = e.TotalCents
	state.TotalCents = e.TotalCents
	state.Status = StatusPending
	return state
}

func applyReceiptLineAdded(state State, e v1.ReceiptLineAdded) State {
	if state.Lines == nil {
		state.Lines = make(map[string]ReceiptLine)
	}
	state.Lines[e.LineID] = ReceiptLine{
		LineID:      e.LineID,
		Merchant:    e.Merchant,
		AmountCents: e.AmountCents,
	}
	state.TotalCents += e.AmountCents
	return state
}

func applyApproved(state State, e v2.ExpenseApproved) State {
	state.Status = StatusApproved
	state.ApproverID = e.ApproverID
	state.ApprovedAt = e.ApprovedAt
	state.CostCenter = e.CostCenter
	return state
}

func applyRejected(state State, e v1.ExpenseRejected) State {
	state.Status = StatusRejected
	state.RejectedBy = e.ApproverID
	state.RejectionReason = e.Reason
	state.RejectedAt = e.RejectedAt
	return state
}
