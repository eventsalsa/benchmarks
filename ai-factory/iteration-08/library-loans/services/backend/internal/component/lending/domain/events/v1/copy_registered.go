package v1

// CopyRegistered records that a new library copy was registered.
type CopyRegistered struct {
	CopyID            string `json:"copy_id"`
	ISBN              string `json:"isbn"`
	Title             string `json:"title"`
	DailyLateFeeCents int64  `json:"daily_late_fee_cents"`
	MaxLoanDays       int64  `json:"max_loan_days"`
}

// EventName returns the canonical domain event name.
func (CopyRegistered) EventName() string { return "CopyRegistered" }
