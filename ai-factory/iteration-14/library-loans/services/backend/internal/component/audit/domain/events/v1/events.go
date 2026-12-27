package v1

import "time"

// AuditEntryRecorded is emitted when an immutable audit record is captured.
type AuditEntryRecorded struct {
	RecordID    string    `json:"record_id"`
	Action      string    `json:"action"`
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	CopyID      string    `json:"copy_id"`
	Damaged     bool      `json:"damaged"`
	OverdueDays int64     `json:"overdue_days"`
	OccurredAt  time.Time `json:"occurred_at"`
}
