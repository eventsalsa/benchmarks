package v1

import "time"

// CopyCheckedOut records that a copy was checked out to a patron.
type CopyCheckedOut struct {
	CopyID       string    `json:"copy_id"`
	PatronID     string    `json:"patron_id"`
	CheckoutRef  string    `json:"checkout_ref"`
	CheckedOutAt time.Time `json:"checked_out_at"`
	DueAt        time.Time `json:"due_at"`
}

// EventName returns the canonical domain event name.
func (CopyCheckedOut) EventName() string { return "CopyCheckedOut" }
