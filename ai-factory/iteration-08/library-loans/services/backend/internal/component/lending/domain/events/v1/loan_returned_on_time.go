package v1

import "time"

// LoanReturnedOnTime records that a checked-out copy was returned at or before its due date.
type LoanReturnedOnTime struct {
	CopyID      string    `json:"copy_id"`
	PatronID    string    `json:"patron_id"`
	CheckoutRef string    `json:"checkout_ref"`
	ReturnRef   string    `json:"return_ref"`
	ReturnedAt  time.Time `json:"returned_at"`
}

// EventName returns the canonical domain event name.
func (LoanReturnedOnTime) EventName() string { return "LoanReturnedOnTime" }
