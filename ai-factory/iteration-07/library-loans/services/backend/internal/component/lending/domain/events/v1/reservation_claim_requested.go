package v1

// ReservationClaimRequested records that a checkout claimed a ready
// reservation and must be reflected on the ReservationQueue aggregate.
type ReservationClaimRequested struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	LoanID        string `json:"loan_id"`
	PatronID      string `json:"patron_id"`
	ClaimedAt     string `json:"claimed_at"`
}

// EventName returns the canonical event name.
func (ReservationClaimRequested) EventName() string { return "ReservationClaimRequested" }
