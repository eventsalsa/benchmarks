package public

import "time"

const (
	TopicLateFeeAssessed = "fines.integration.late_fee_assessed.v1"
	TopicFinePaid        = "fines.integration.fine_paid.v1"
	TopicFineWaived      = "fines.integration.fine_waived.v1"
)

type AssessLateFee struct {
	FineID      string
	LoanID      string
	PatronID    string
	DaysOverdue int64
	AmountCents int64
	Currency    string
	AssessedAt  time.Time
}

type PayFine struct {
	FineID string
}

type WaiveFine struct {
	FineID string
	Reason string
}

type ListPatronFines struct {
	PatronID string
	Status   string
}

type FineView struct {
	FineID      string     `json:"fine_id"`
	LoanID      string     `json:"loan_id"`
	PatronID    string     `json:"patron_id"`
	DaysOverdue int64      `json:"days_overdue"`
	AmountCents int64      `json:"amount_cents"`
	Currency    string     `json:"currency"`
	Status      string     `json:"status"`
	WaiveReason string     `json:"waive_reason,omitempty"`
	AssessedAt  time.Time  `json:"assessed_at"`
	SettledAt   *time.Time `json:"settled_at,omitempty"`
}

type FineContract struct {
	FineID      string    `json:"fine_id"`
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	AmountCents int64     `json:"amount_cents"`
	Status      string    `json:"status"`
	OccurredAt  time.Time `json:"occurred_at"`
}
