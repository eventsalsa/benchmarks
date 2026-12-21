package v1

// LateFeeAssessed records that a late fee was assessed on a patron account.
type LateFeeAssessed struct {
	PatronID   string `json:"patron_id"`
	LoanID     string `json:"loan_id"`
	CopyID     string `json:"copy_id"`
	LateDays   int64  `json:"late_days"`
	FeeCents   int64  `json:"fee_cents"`
	AssessedAt string `json:"assessed_at"`
}

// EventName returns the canonical event name.
func (LateFeeAssessed) EventName() string { return "LateFeeAssessed" }
