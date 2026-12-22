package domain

import eventsv1 "treasury-ledger/backend/internal/component/payouts/domain/events/v1"

// PayoutAudit is the aggregate state of an independent payout audit record.
type PayoutAudit struct {
	ID          string `json:"id"`
	PayoutID    string `json:"payout_id"`
	ExpenseID   string `json:"expense_id"`
	AmountCents int64  `json:"amount_cents"`
	Recorded    bool   `json:"recorded"`
}

// InitialPayoutAudit returns the empty state for a new payout audit stream.
func InitialPayoutAudit(id string) PayoutAudit {
	return PayoutAudit{ID: id}
}

// EvolvePayoutAudit applies a single domain event to the payout audit state.
func EvolvePayoutAudit(state PayoutAudit, event any) PayoutAudit {
	switch ev := event.(type) {
	case eventsv1.PayoutAuditRecorded:
		state.ID = ev.AuditID
		state.PayoutID = ev.PayoutID
		state.ExpenseID = ev.ExpenseID
		state.AmountCents = ev.AmountCents
		state.Recorded = true
	}
	return state
}
