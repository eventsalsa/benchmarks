package commands

import "time"

// CheckoutCopy is the public command contract for checking out a copy.
type CheckoutCopy struct {
	CopyID       string
	PatronID     string
	CheckoutRef  string
	CheckedOutAt time.Time
}
