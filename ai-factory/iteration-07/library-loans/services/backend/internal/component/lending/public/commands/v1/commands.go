// Package v1 defines versioned lending command contracts.
package v1

// RegisterCopy registers a physical library copy.
type RegisterCopy struct {
	CopyID       string `json:"copy_id"`
	ISBN         string `json:"isbn"`
	Title        string `json:"title"`
	RegisteredAt string `json:"registered_at"`
}

// CheckoutCopy loans an available copy to a patron.
type CheckoutCopy struct {
	CopyID        string `json:"copy_id"`
	LoanID        string `json:"loan_id"`
	PatronID      string `json:"patron_id"`
	ReservationID string `json:"reservation_id,omitempty"`
	LoanDays      int    `json:"loan_days"`
	CheckedOutAt  string `json:"checked_out_at"`
}

// ReturnCopy returns a checked-out copy to the library.
type ReturnCopy struct {
	CopyID     string `json:"copy_id"`
	LoanID     string `json:"loan_id"`
	PatronID   string `json:"patron_id"`
	ReturnedAt string `json:"returned_at"`
}

// ReserveCopy places a patron in a copy's reservation queue.
type ReserveCopy struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	PatronID      string `json:"patron_id"`
	PlacedAt      string `json:"placed_at"`
}

// CancelReservation cancels a patron's active reservation for a copy.
type CancelReservation struct {
	CopyID        string `json:"copy_id"`
	ReservationID string `json:"reservation_id"`
	PatronID      string `json:"patron_id"`
	CancelledAt   string `json:"cancelled_at"`
}
