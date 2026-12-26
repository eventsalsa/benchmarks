package v1

import "time"

type CopyRestocked struct {
	CopyID      string    `json:"copy_id"`
	LoanID      string    `json:"loan_id"`
	RestockedAt time.Time `json:"restocked_at"`
}
