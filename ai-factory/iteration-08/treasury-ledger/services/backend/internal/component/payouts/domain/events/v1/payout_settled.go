package v1

// PayoutSettled records a payout settled by the bank.
type PayoutSettled struct {
	PayoutID    string `json:"payout_id"`
	ExternalRef string `json:"external_ref"`
	SettledAt   string `json:"settled_at"`
}
