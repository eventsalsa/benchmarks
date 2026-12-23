package v1

import "time"

// PatronSuspended records that a patron suspension hold was placed after repeated late fees.
type PatronSuspended struct {
	PatronID     string    `json:"patron_id"`
	LateFeeCount int64     `json:"late_fee_count"`
	SuspendedAt  time.Time `json:"suspended_at"`
}

func (PatronSuspended) isEvent() {}
