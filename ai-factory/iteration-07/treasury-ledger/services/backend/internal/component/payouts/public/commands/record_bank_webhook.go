package commands

// RecordBankWebhook is the public command contract to record a verified bank webhook.
type RecordBankWebhook struct {
	PayoutID      string `json:"payout_id"`
	WebhookID     string `json:"webhook_id"`
	Status        string `json:"status"`
	BankReference string `json:"bank_reference"`
	Reason        string `json:"reason"`
}
