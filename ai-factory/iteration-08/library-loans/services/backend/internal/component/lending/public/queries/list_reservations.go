package queries

// ListReservations is the query that lists reservations for a copy.
type ListReservations struct {
	CopyID string
}

// ListReservationsResult is the result of ListReservations.
type ListReservationsResult struct {
	Reservations []ReservationEntry
}
