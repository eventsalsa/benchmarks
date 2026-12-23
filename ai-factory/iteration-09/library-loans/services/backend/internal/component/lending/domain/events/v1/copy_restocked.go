package v1

import "time"

// CopyRestocked records an intact returned copy transitioning to available.
type CopyRestocked struct {
	CopyID      string    `json:"copy_id"`
	LoanID      string    `json:"loan_id"`
	RestockedAt time.Time `json:"restocked_at"`
}

func (CopyRestocked) isEvent() {}
