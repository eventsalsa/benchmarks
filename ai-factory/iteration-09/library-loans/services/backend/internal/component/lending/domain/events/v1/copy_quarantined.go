package v1

import "time"

// CopyQuarantined records a damaged returned copy transitioning to quarantined.
type CopyQuarantined struct {
	CopyID        string    `json:"copy_id"`
	LoanID        string    `json:"loan_id"`
	QuarantinedAt time.Time `json:"quarantined_at"`
}

func (CopyQuarantined) isEvent() {}
