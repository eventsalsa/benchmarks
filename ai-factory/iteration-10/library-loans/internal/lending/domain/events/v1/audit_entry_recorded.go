package v1

import "time"

type AuditEntryRecorded struct {
	AuditID     string    `json:"audit_id"`
	LoanID      string    `json:"loan_id"`
	CopyID      string    `json:"copy_id"`
	PatronID    string    `json:"patron_id"`
	Condition   string    `json:"condition"`
	OverdueDays int64     `json:"overdue_days"`
	RecordedAt  time.Time `json:"recorded_at"`
}
