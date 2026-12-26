package v1

import "time"

type CheckoutAuditRecorded struct {
	AuditID    string    `json:"audit_id"`
	LoanID     string    `json:"loan_id"`
	PatronID   string    `json:"patron_id"`
	CopyID     string    `json:"copy_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

func (CheckoutAuditRecorded) EventType() string { return "CheckoutAuditRecorded" }

type ReturnAuditRecorded struct {
	AuditID    string    `json:"audit_id"`
	LoanID     string    `json:"loan_id"`
	PatronID   string    `json:"patron_id"`
	CopyID     string    `json:"copy_id"`
	Condition  string    `json:"condition"`
	OccurredAt time.Time `json:"occurred_at"`
}

func (ReturnAuditRecorded) EventType() string { return "ReturnAuditRecorded" }

type LateFeeAuditRecorded struct {
	AuditID     string    `json:"audit_id"`
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	CopyID      string    `json:"copy_id"`
	DaysOverdue int64     `json:"days_overdue"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	OccurredAt  time.Time `json:"occurred_at"`
}

func (LateFeeAuditRecorded) EventType() string { return "LateFeeAuditRecorded" }
