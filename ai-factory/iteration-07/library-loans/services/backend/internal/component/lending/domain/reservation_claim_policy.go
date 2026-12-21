package domain

// ReservationClaimRequestedNotice is the translated inbound integration
// contract payload evaluated by the pure reservation-claim policy.
type ReservationClaimRequestedNotice struct {
	CopyID        string
	ReservationID string
	LoanID        string
	PatronID      string
	ClaimedAt     string
}

// EvaluateReservationClaimPolicy decides that every checkout claim request
// should claim the matching ready reservation.
func EvaluateReservationClaimPolicy(notice ReservationClaimRequestedNotice) []ClaimReservation {
	return []ClaimReservation{
		{
			CopyID:        notice.CopyID,
			ReservationID: notice.ReservationID,
			LoanID:        notice.LoanID,
			PatronID:      notice.PatronID,
			ClaimedAt:     notice.ClaimedAt,
		},
	}
}
