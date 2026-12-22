package commands

// PrepareBankSubmission is the public v1 command contract for preparing a payout submission.
type PrepareBankSubmission struct {
	PayoutID   string `json:"payout_id"`
	PreparedAt string `json:"prepared_at"`
}
