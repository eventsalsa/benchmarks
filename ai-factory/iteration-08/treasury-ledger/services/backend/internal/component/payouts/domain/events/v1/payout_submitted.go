package v1

// PayoutSubmitted records a successful bank submission for a payout.
type PayoutSubmitted struct {
	PayoutID    string `json:"payout_id"`
	ExternalRef string `json:"external_ref"`
	SubmittedAt string `json:"submitted_at"`
}
