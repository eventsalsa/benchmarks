package domain

import (
	"time"

	v1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v1"
	v2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain/events/v2"
)

const StreamType = "reimbursement"

type Status string

const (
	StatusRequested Status = "requested"
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
)

type State struct {
	ID            string    `json:"id"`
	ExpenseID     string    `json:"expense_id,omitempty"`
	EmployeeID    string    `json:"employee_id,omitempty"`
	Currency      string    `json:"currency,omitempty"`
	AmountCents   int64     `json:"amount_cents"`
	CostCenter    string    `json:"cost_center,omitempty"`
	Status        Status    `json:"status,omitempty"`
	RequestedAt   time.Time `json:"requested_at,omitempty"`
	BankReference string    `json:"bank_reference,omitempty"`
	SettledAt     time.Time `json:"settled_at,omitempty"`
	FailureReason string    `json:"failure_reason,omitempty"`
	FailedAt      time.Time `json:"failed_at,omitempty"`
}

func Initial(id string) State {
	return State{ID: id}
}

func (s State) Exists() bool {
	return s.Status != ""
}

func Evolve(state State, event any) State {
	switch e := event.(type) {
	case v1.PayoutRequested:
		return applyRequested(state, v2.Upcast(e))
	case *v1.PayoutRequested:
		return applyRequested(state, v2.Upcast(*e))
	case v2.PayoutRequested:
		return applyRequested(state, e)
	case *v2.PayoutRequested:
		return applyRequested(state, *e)
	case v1.PayoutSucceeded:
		return applySucceeded(state, e)
	case *v1.PayoutSucceeded:
		return applySucceeded(state, *e)
	case v1.PayoutFailed:
		return applyFailed(state, e)
	case *v1.PayoutFailed:
		return applyFailed(state, *e)
	default:
		return state
	}
}

func applyRequested(state State, e v2.PayoutRequested) State {
	state.ID = e.ReimbursementID
	state.ExpenseID = e.ExpenseID
	state.EmployeeID = e.EmployeeID
	state.Currency = e.Currency
	state.AmountCents = e.AmountCents
	state.CostCenter = e.CostCenter
	state.RequestedAt = e.RequestedAt
	state.Status = StatusRequested
	return state
}

func applySucceeded(state State, e v1.PayoutSucceeded) State {
	state.Status = StatusSucceeded
	state.BankReference = e.BankReference
	state.SettledAt = e.SettledAt
	return state
}

func applyFailed(state State, e v1.PayoutFailed) State {
	state.Status = StatusFailed
	state.FailureReason = e.FailureReason
	state.FailedAt = e.FailedAt
	return state
}
