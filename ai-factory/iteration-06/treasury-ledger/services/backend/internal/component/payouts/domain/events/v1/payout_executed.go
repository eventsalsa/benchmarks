package v1

// PayoutExecuted records that the bank gateway executed a payout.
type PayoutExecuted struct {
	PayoutID   string `json:"payout_id"`
	ExpenseID  string `json:"expense_id"`
	GatewayRef string `json:"gateway_ref"`
	ExecutedAt string `json:"executed_at"`
}
