package v1

import "time"

type CopyQuarantined struct {
	CopyID        string    `json:"copy_id"`
	LoanID        string    `json:"loan_id"`
	Reason        string    `json:"reason"`
	QuarantinedAt time.Time `json:"quarantined_at"`
}
