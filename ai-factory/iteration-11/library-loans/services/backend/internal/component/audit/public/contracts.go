package public

import "time"

type RecordCheckoutAudit struct {
	AuditID       string
	SourceEventID string
	LoanID        string
	PatronID      string
	CopyID        string
	OccurredAt    time.Time
}

type RecordReturnAudit struct {
	AuditID       string
	SourceEventID string
	LoanID        string
	PatronID      string
	CopyID        string
	Condition     string
	OccurredAt    time.Time
}

type RecordLateFeeAudit struct {
	AuditID       string
	SourceEventID string
	LoanID        string
	PatronID      string
	CopyID        string
	DaysOverdue   int64
	AmountCents   int64
	Currency      string
	OccurredAt    time.Time
}

type ListAuditRecords struct {
	LoanID    string
	PatronID  string
	CopyID    string
	EventType string
}

type AuditRecordView struct {
	AuditID       string    `json:"audit_id"`
	SourceEventID string    `json:"source_event_id"`
	EventType     string    `json:"event_type"`
	LoanID        string    `json:"loan_id"`
	PatronID      string    `json:"patron_id"`
	CopyID        string    `json:"copy_id"`
	Condition     string    `json:"condition,omitempty"`
	DaysOverdue   int64     `json:"days_overdue,omitempty"`
	AmountCents   int64     `json:"amount_cents,omitempty"`
	Currency      string    `json:"currency,omitempty"`
	OccurredAt    time.Time `json:"occurred_at"`
}
