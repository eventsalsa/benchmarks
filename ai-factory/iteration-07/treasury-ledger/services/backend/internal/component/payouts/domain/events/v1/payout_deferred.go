package v1

// PayoutDeferred records a bank-deferred payout callback.
type PayoutDeferred struct {
	PayoutID  string `json:"payout_id"`
	ExpenseID string `json:"expense_id"`
	Reason    string `json:"reason"`
	WebhookID string `json:"webhook_id"`
}

// IsPayoutEvent marks PayoutDeferred as a payout domain event.
func (PayoutDeferred) IsPayoutEvent() {}
