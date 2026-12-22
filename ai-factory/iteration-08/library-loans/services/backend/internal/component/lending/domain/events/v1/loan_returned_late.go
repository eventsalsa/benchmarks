package v1

import "time"

// LoanReturnedLate records that a checked-out copy was returned after its due date.
type LoanReturnedLate struct {
	CopyID      string    `json:"copy_id"`
	PatronID    string    `json:"patron_id"`
	CheckoutRef string    `json:"checkout_ref"`
	ReturnRef   string    `json:"return_ref"`
	ReturnedAt  time.Time `json:"returned_at"`
	DueAt       time.Time `json:"due_at"`
	DaysLate    int64     `json:"days_late"`
	FeeCents    int64     `json:"fee_cents"`
}

// EventName returns the canonical domain event name.
func (LoanReturnedLate) EventName() string { return "LoanReturnedLate" }
