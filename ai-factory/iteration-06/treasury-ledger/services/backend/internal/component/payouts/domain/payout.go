package domain

import (
	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
)

type Status string

const (
	StatusQueued   Status = "Queued"
	StatusExecuted Status = "Executed"
	StatusFailed   Status = "Failed"
)

// Event is the union of domain events applicable to the Payout aggregate.
type Event = any

type Payout struct {
	ID            string
	Status        Status
	ExpenseID     string
	EmployeeID    string
	AmountCents   int64
	Currency      string
	CostCenter    string
	QueuedAt      string
	GatewayRef    string
	ExecutedAt    string
	FailureReason string
	FailedAt      string
}

// Decider bundles the pure Initial and Evolve functions for the Payout aggregate.
type Decider struct {
	Initial func(id string) Payout
	Evolve  func(state Payout, event Event) Payout
}

// NewDecider returns the Payout decider used by persistence adapters.
func NewDecider() Decider {
	return Decider{Initial: Initial, Evolve: Evolve}
}

// Initial returns the uninitialized state for a payout stream.
func Initial(id string) Payout {
	return Payout{ID: id}
}

// Evolve folds a single domain event into the payout state.
func Evolve(state Payout, event Event) Payout {
	switch e := event.(type) {
	case eventsv2.PayoutQueued:
		resetPayoutForQueue(&state)
		state.ID = e.PayoutID
		state.Status = StatusQueued
		state.ExpenseID = e.ExpenseID
		state.EmployeeID = e.EmployeeID
		state.AmountCents = e.AmountCents
		state.Currency = eventsv2.DefaultCurrency(e.Currency)
		state.CostCenter = eventsv2.DefaultCostCenter(e.CostCenter)
		state.QueuedAt = e.QueuedAt
	case *eventsv2.PayoutQueued:
		if e != nil {
			return Evolve(state, *e)
		}
	case eventsv1.PayoutQueued:
		resetPayoutForQueue(&state)
		state.ID = e.PayoutID
		state.Status = StatusQueued
		state.ExpenseID = e.ExpenseID
		state.EmployeeID = e.EmployeeID
		state.AmountCents = e.AmountCents
		state.Currency = eventsv2.DefaultCurrency(e.Currency)
		state.CostCenter = eventsv2.DefaultCostCenter("")
		state.QueuedAt = e.QueuedAt
	case *eventsv1.PayoutQueued:
		if e != nil {
			return Evolve(state, *e)
		}
	case eventsv1.PayoutExecuted:
		state.Status = StatusExecuted
		state.GatewayRef = e.GatewayRef
		state.ExecutedAt = e.ExecutedAt
	case *eventsv1.PayoutExecuted:
		if e != nil {
			return Evolve(state, *e)
		}
	case eventsv1.PayoutFailed:
		state.Status = StatusFailed
		state.FailureReason = e.Reason
		state.FailedAt = e.FailedAt
	case *eventsv1.PayoutFailed:
		if e != nil {
			return Evolve(state, *e)
		}
	}
	return state
}

func resetPayoutForQueue(state *Payout) {
	state.GatewayRef = ""
	state.ExecutedAt = ""
	state.FailureReason = ""
	state.FailedAt = ""
}
