package v1

import "time"

type PatronSuspended struct {
	PatronID     string    `json:"patron_id"`
	Reason       string    `json:"reason"`
	LateFeeCount int64     `json:"late_fee_count"`
	SuspendedAt  time.Time `json:"suspended_at"`
}
