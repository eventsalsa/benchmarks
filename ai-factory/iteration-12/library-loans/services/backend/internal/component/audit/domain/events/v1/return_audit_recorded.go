package events

import "time"

type ReturnAuditRecorded struct {
	EntryID     string    `json:"entry_id"`
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	CopyID      string    `json:"copy_id"`
	ReturnedAt  time.Time `json:"returned_at"`
	Damaged     bool      `json:"damaged"`
	OverdueDays int64     `json:"overdue_days"`
}
