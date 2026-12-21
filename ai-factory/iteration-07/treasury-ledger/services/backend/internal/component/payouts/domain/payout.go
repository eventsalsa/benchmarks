package domain

import (
	eventsv1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v2"
)

const (
	// SnapshotEvery is the number of committed events between Payout snapshots.
	SnapshotEvery = 5
	// MaxAttempts is the maximum attempt count including the initial queue.
	MaxAttempts = 3
)

// Event is implemented by all versioned Payout domain events.
type Event interface {
	IsPayoutEvent()
}

// Status represents the lifecycle status of a Payout.
type Status string

const (
	StatusNone     Status = ""
	StatusQueued   Status = "QUEUED"
	StatusSettled  Status = "SETTLED"
	StatusDeferred Status = "DEFERRED"
	StatusFailed   Status = "FAILED"
)

// Payout is the aggregate state of a bank payout.
type Payout struct {
	WebhookIDs    map[string]struct{}
	PayoutID      string
	ExpenseID     string
	SubmitterID   string
	Currency      string
	CostCenter    string
	Status        Status
	BankReference string
	FailureReason string
	LastWebhookID string
	RequestedBy   string
	AmountCents   int64
	AttemptCount  int64
}

// Initial returns the empty state for a new Payout stream.
func Initial(_ string) Payout {
	return Payout{Status: StatusNone}
}

// Evolve folds a single domain event into the Payout state.
func Evolve(state Payout, event Event) Payout {
	switch ev := event.(type) {
	case eventsv1.PayoutQueued:
		upcasted := eventsv2.UpcastFrom(ev)
		state.PayoutID = upcasted.PayoutID
		state.ExpenseID = upcasted.ExpenseID
		state.SubmitterID = upcasted.SubmitterID
		state.AmountCents = upcasted.AmountCents
		state.Currency = upcasted.Currency
		state.CostCenter = upcasted.CostCenter
		state.Status = StatusQueued
		state.AttemptCount = 1
		return state
	case eventsv2.PayoutQueued:
		state.PayoutID = ev.PayoutID
		state.ExpenseID = ev.ExpenseID
		state.SubmitterID = ev.SubmitterID
		state.AmountCents = ev.AmountCents
		state.Currency = ev.Currency
		state.CostCenter = ev.CostCenter
		state.Status = StatusQueued
		state.AttemptCount = 1
		return state
	case eventsv1.PayoutSettled:
		state.Status = StatusSettled
		state.BankReference = ev.BankReference
		state.LastWebhookID = ev.WebhookID
		state.WebhookIDs = addWebhookID(state.WebhookIDs, ev.WebhookID)
		return state
	case eventsv1.PayoutDeferred:
		state.Status = StatusDeferred
		state.FailureReason = ev.Reason
		state.LastWebhookID = ev.WebhookID
		state.WebhookIDs = addWebhookID(state.WebhookIDs, ev.WebhookID)
		return state
	case eventsv1.PayoutRetried:
		state.Status = StatusQueued
		state.AttemptCount = ev.AttemptCount
		state.RequestedBy = ev.RequestedBy
		return state
	case eventsv1.PayoutFailed:
		state.Status = StatusFailed
		state.FailureReason = ev.Reason
		return state
	default:
		return state
	}
}

func addWebhookID(source map[string]struct{}, id string) map[string]struct{} {
	out := make(map[string]struct{}, len(source)+1)
	for key := range source {
		out[key] = struct{}{}
	}
	if id != "" {
		out[id] = struct{}{}
	}
	return out
}
