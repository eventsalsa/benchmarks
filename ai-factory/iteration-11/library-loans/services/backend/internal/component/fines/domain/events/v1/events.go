package v1

import "time"

type LateFeeAssessed struct {
	FineID      string    `json:"fine_id"`
	LoanID      string    `json:"loan_id"`
	PatronID    string    `json:"patron_id"`
	DaysOverdue int64     `json:"days_overdue"`
	AmountCents int64     `json:"amount_cents"`
	Currency    string    `json:"currency"`
	AssessedAt  time.Time `json:"assessed_at"`
}

func (LateFeeAssessed) EventType() string { return "LateFeeAssessed" }

type FinePaid struct {
	FineID string    `json:"fine_id"`
	PaidAt time.Time `json:"paid_at"`
}

func (FinePaid) EventType() string { return "FinePaid" }

type FineWaived struct {
	FineID   string    `json:"fine_id"`
	Reason   string    `json:"reason"`
	WaivedAt time.Time `json:"waived_at"`
}

func (FineWaived) EventType() string { return "FineWaived" }
