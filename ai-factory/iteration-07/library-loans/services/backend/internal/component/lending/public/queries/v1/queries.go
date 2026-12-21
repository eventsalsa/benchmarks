package queriesv1

// GetCopy requests the copy_catalog entry for a copy.
type GetCopy struct {
	CopyID string
}

// GetPatronLateFees requests the patron_late_fees summary for a patron.
type GetPatronLateFees struct {
	PatronID string
}

// GetReservationQueue requests the reservation_queue view for a copy.
type GetReservationQueue struct {
	CopyID string
}
