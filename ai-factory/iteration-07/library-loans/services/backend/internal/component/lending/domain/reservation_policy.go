package domain

// LoanReturnedNotice is the translated inbound integration contract payload
// evaluated by the pure reservation policy.
type LoanReturnedNotice struct {
	CopyID     string
	LoanID     string
	PatronID   string
	ReturnedAt string
	DueAt      string
	LateDays   int64
}

// EvaluateReservationPolicy decides that every returned copy should check its
// reservation queue for the next patron to notify.
func EvaluateReservationPolicy(notice LoanReturnedNotice) []OfferNextReservation {
	return []OfferNextReservation{
		{
			CopyID:    notice.CopyID,
			LoanID:    notice.LoanID,
			CheckedAt: notice.ReturnedAt,
		},
	}
}
