package v1

import "time"

// LateFeeAssessed records that a late fee was assessed for a late return.
type LateFeeAssessed struct {
	FeeID       string    `json:"fee_id"`
	CopyID      string    `json:"copy_id"`
	PatronID    string    `json:"patron_id"`
	ReturnRef   string    `json:"return_ref"`
	DaysLate    int64     `json:"days_late"`
	AmountCents int64     `json:"amount_cents"`
	AssessedAt  time.Time `json:"assessed_at"`
}

// EventName returns the canonical domain event name.
func (LateFeeAssessed) EventName() string { return "LateFeeAssessed" }
