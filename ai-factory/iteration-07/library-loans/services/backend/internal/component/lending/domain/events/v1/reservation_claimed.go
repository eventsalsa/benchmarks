package v1

// ReservationClaimed records that a ready reservation was claimed by a loan.
type ReservationClaimed struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	LoanID        string `json:"loan_id"`
	PatronID      string `json:"patron_id"`
	ClaimedAt     string `json:"claimed_at"`
}

// EventName returns the canonical event name.
func (ReservationClaimed) EventName() string { return "ReservationClaimed" }
