package v1

// PayoutSubmissionPrepared records a payout prepared for bank submission.
type PayoutSubmissionPrepared struct {
	PayoutID       string `json:"payout_id"`
	IdempotencyKey string `json:"idempotency_key"`
	AmountCents    int64  `json:"amount_cents"`
	PreparedAt     string `json:"prepared_at"`
}
