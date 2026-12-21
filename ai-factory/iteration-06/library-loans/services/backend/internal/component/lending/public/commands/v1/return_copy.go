package commands

import "time"

type ReturnCopy struct {
	CopyID     string    `json:"copy_id"`
	LoanID     string    `json:"loan_id"`
	ReturnedAt time.Time `json:"returned_at"`
}
