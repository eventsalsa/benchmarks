package v1

import "time"

// LateFeeAssessed is emitted when a late fee is assessed for an overdue return.
type LateFeeAssessed struct {
	FineID      string    `json:"fine_id"`
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	CopyID      string    `json:"copy_id"`
	OverdueDays int64     `json:"overdue_days"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	AssessedAt  time.Time `json:"assessed_at"`
}

// FinePaid is emitted when an open fine is paid.
type FinePaid struct {
	FineID   string    `json:"fine_id"`
	PatronID string    `json:"patron_id"`
	PaidAt   time.Time `json:"paid_at"`
}

// FineWaived is emitted when an open fine is waived.
type FineWaived struct {
	FineID   string    `json:"fine_id"`
	PatronID string    `json:"patron_id"`
	Reason   string    `json:"reason"`
	WaivedAt time.Time `json:"waived_at"`
}
