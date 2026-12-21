package v1

// ReservationQueueEmpty records that a returned copy had no queued reservation
// to promote.
type ReservationQueueEmpty struct {
	CopyID    string `json:"copy_id"`
	LoanID    string `json:"loan_id"`
	CheckedAt string `json:"checked_at"`
}

// EventName returns the canonical event name.
func (ReservationQueueEmpty) EventName() string { return "ReservationQueueEmpty" }
