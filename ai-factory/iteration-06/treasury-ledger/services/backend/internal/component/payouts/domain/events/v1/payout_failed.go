package v1

// PayoutFailed records that the bank gateway declined or failed a payout.
type PayoutFailed struct {
	PayoutID  string `json:"payout_id"`
	ExpenseID string `json:"expense_id"`
	Reason    string `json:"reason"`
	FailedAt  string `json:"failed_at"`
}
