package domain

import (
	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
	eventsv2 "treasury-ledger/backend/internal/component/payouts/domain/events/v2"
)

// MaxPayoutRetries is the maximum number of retries allowed for a payout.
const MaxPayoutRetries int64 = 3

// PayoutStatus is the lifecycle status of a payout.
type PayoutStatus string

const (
	PayoutStatusQueued    PayoutStatus = "queued"
	PayoutStatusPrepared  PayoutStatus = "prepared"
	PayoutStatusSubmitted PayoutStatus = "submitted"
	PayoutStatusSettled   PayoutStatus = "settled"
	PayoutStatusFailed    PayoutStatus = "failed"
	PayoutStatusRetrying  PayoutStatus = "retrying"
)

// Payout is the aggregate state of a bank payout.
type Payout struct {
	ID             string       `json:"id"`
	ExpenseID      string       `json:"expense_id"`
	RecipientID    string       `json:"recipient_id"`
	AmountCents    int64        `json:"amount_cents"`
	Currency       string       `json:"currency"`
	CostCenter     string       `json:"cost_center"`
	Status         PayoutStatus `json:"status"`
	IdempotencyKey string       `json:"idempotency_key"`
	ExternalRef    string       `json:"external_ref"`
	FailureCode    string       `json:"failure_code"`
	FailureReason  string       `json:"failure_reason"`
	RetryCount     int64        `json:"retry_count"`
}

// InitialPayout returns the empty state for a new payout stream.
func InitialPayout(id string) Payout {
	return Payout{ID: id}
}

// EvolvePayout applies a single domain event to the payout state.
func EvolvePayout(state Payout, event any) Payout {
	switch ev := event.(type) {
	case eventsv1.PayoutQueued:
		state.ID = ev.PayoutID
		state.ExpenseID = ev.ExpenseID
		state.RecipientID = ev.RecipientID
		state.AmountCents = ev.AmountCents
		state.Currency = eventsv2.DefaultCurrency
		state.CostCenter = eventsv2.DefaultCostCenter
		state.Status = PayoutStatusQueued
	case eventsv2.PayoutQueued:
		ev = ev.WithDefaults()
		state.ID = ev.PayoutID
		state.ExpenseID = ev.ExpenseID
		state.RecipientID = ev.RecipientID
		state.AmountCents = ev.AmountCents
		state.Currency = ev.Currency
		state.CostCenter = ev.CostCenter
		state.Status = PayoutStatusQueued
	case eventsv1.PayoutSubmissionPrepared:
		state.Status = PayoutStatusPrepared
		state.IdempotencyKey = ev.IdempotencyKey
		state.AmountCents = ev.AmountCents
	case eventsv1.PayoutSubmitted:
		state.Status = PayoutStatusSubmitted
		state.ExternalRef = ev.ExternalRef
	case eventsv1.PayoutFailed:
		state.Status = PayoutStatusFailed
		state.FailureCode = ev.FailureCode
		state.FailureReason = ev.Reason
	case eventsv1.PayoutSettled:
		state.Status = PayoutStatusSettled
		state.ExternalRef = ev.ExternalRef
	case eventsv1.PayoutRetried:
		state.Status = PayoutStatusRetrying
		state.RetryCount = ev.RetryCount
	}
	return state
}

func (p Payout) exists() bool {
	return p.Status != ""
}
