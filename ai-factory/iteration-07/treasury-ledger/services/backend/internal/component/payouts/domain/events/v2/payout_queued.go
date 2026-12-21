package v2

import (
	"strings"

	v1 "github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain/events/v1"
)

// PayoutQueued records a payout queued for bank transfer including its cost center.
type PayoutQueued struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	SubmitterID string `json:"submitter_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	CostCenter  string `json:"cost_center"`
}

// IsPayoutEvent marks PayoutQueued v2 as a payout domain event.
func (PayoutQueued) IsPayoutEvent() {}

// UpcastFrom converts a historical v1 PayoutQueued event to v2, applying deterministic defaults.
func UpcastFrom(v1Event v1.PayoutQueued) PayoutQueued {
	currency := v1Event.Currency
	if strings.TrimSpace(currency) == "" {
		currency = "USD"
	}
	return PayoutQueued{
		PayoutID:    v1Event.PayoutID,
		ExpenseID:   v1Event.ExpenseID,
		SubmitterID: v1Event.SubmitterID,
		AmountCents: v1Event.AmountCents,
		Currency:    currency,
		CostCenter:  "GENERAL",
	}
}
