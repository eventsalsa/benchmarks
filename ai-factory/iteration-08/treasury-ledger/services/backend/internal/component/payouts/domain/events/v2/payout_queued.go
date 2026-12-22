package v2

import (
	"strings"

	eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"
)

const (
	DefaultCurrency   = "USD"
	DefaultCostCenter = "GENERAL"
)

// PayoutQueued records a payout queued for bank submission.
type PayoutQueued struct {
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	RecipientID string `json:"recipient_id"`
	AmountCents int64  `json:"amount_cents"`
	Currency    string `json:"currency"`
	CostCenter  string `json:"cost_center"`
	QueuedAt    string `json:"queued_at"`
}

// UpcastFrom lifts a historical v1 PayoutQueued into v2, defaulting the new v2 fields.
func (PayoutQueued) UpcastFrom(prev eventsv1.PayoutQueued) (PayoutQueued, error) {
	return PayoutQueued{
		PayoutID:    prev.PayoutID,
		ExpenseID:   prev.ExpenseID,
		RecipientID: prev.RecipientID,
		AmountCents: prev.AmountCents,
		Currency:    DefaultCurrency,
		CostCenter:  DefaultCostCenter,
		QueuedAt:    prev.QueuedAt,
	}, nil
}

// WithDefaults fills blank Currency and CostCenter with their contract defaults.
func (e PayoutQueued) WithDefaults() PayoutQueued {
	if strings.TrimSpace(e.Currency) == "" {
		e.Currency = DefaultCurrency
	}
	if strings.TrimSpace(e.CostCenter) == "" {
		e.CostCenter = DefaultCostCenter
	}
	return e
}
