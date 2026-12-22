package commands

// RecordBankWebhook is the public v1 command contract for a verified bank webhook.
type RecordBankWebhook struct {
	PayoutID    string `json:"payout_id"`
	ExternalRef string `json:"external_ref"`
	Status      string `json:"status"`
	FailureCode string `json:"failure_code"`
	Reason      string `json:"reason"`
	OccurredAt  string `json:"occurred_at"`
}
