package v1

// LateReturnRecorded records that a returned loan was late and must be
// evaluated by the late-fee policy.
type LateReturnRecorded struct {
	CopyID     string `json:"copy_id"`
	LoanID     string `json:"loan_id"`
	PatronID   string `json:"patron_id"`
	LateDays   int64  `json:"late_days"`
	ReturnedAt string `json:"returned_at"`
}

// EventName returns the canonical event name.
func (LateReturnRecorded) EventName() string { return "LateReturnRecorded" }
