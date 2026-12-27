// Package events holds immutable v1 domain events for the audit bounded context.
package events

import "time"

// LoanReturnAudited is emitted when a loan return is audited.
type LoanReturnAudited struct {
	AuditID     string    `json:"audit_id"`
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	CopyID      string    `json:"copy_id"`
	Condition   string    `json:"condition"`
	OverdueDays int64     `json:"overdue_days"`
	ReturnedAt  time.Time `json:"returned_at"`
	DueAt       time.Time `json:"due_at"`
	RecordedAt  time.Time `json:"recorded_at"`
}
