package commands

// RecordBankSubmissionOutcome is the public v1 command contract for recording a bank submission result.
type RecordBankSubmissionOutcome struct {
	PayoutID    string `json:"payout_id"`
	Succeeded   bool   `json:"succeeded"`
	ExternalRef string `json:"external_ref"`
	FailureCode string `json:"failure_code"`
	Reason      string `json:"reason"`
	OccurredAt  string `json:"occurred_at"`
}
