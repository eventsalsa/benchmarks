package v1

// PayoutSettled records final bank settlement of a payout.
type PayoutSettled struct {
	PayoutID      string `json:"payout_id"`
	ExpenseID     string `json:"expense_id"`
	BankReference string `json:"bank_reference"`
	WebhookID     string `json:"webhook_id"`
}

// IsPayoutEvent marks PayoutSettled as a payout domain event.
func (PayoutSettled) IsPayoutEvent() {}
