package domain

import eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"

// ClaimReservation marks a ready reservation as claimed by a loan.
type ClaimReservation struct {
	CopyID        string
	ReservationID string
	LoanID        string
	PatronID      string
	ClaimedAt     string
}

// DecideClaimReservation validates the claim, preserves same-loan/patron claim
// idempotency, rejects missing/non-ready/mismatched reservations, and emits
// ReservationClaimed for a matching ready reservation.
func DecideClaimReservation(state ReservationQueueState, cmd ClaimReservation) ([]eventsv1.Event, error) {
	if err := validateCopyID(cmd.CopyID); err != nil {
		return nil, err
	}
	if err := validateReservationID(cmd.ReservationID); err != nil {
		return nil, err
	}
	if err := validateLoanID(cmd.LoanID); err != nil {
		return nil, err
	}
	if err := validatePatronID(cmd.PatronID); err != nil {
		return nil, err
	}
	if _, err := parseTimestamp(cmd.ClaimedAt); err != nil {
		return nil, err
	}
	for _, entry := range state.Entries {
		if entry.ReservationID != cmd.ReservationID {
			continue
		}
		if entry.Status == ReservationStatusClaimed &&
			entry.LoanID == cmd.LoanID && entry.PatronID == cmd.PatronID {
			return nil, nil
		}
		if entry.PatronID != cmd.PatronID {
			return nil, ErrWrongReservationPatron
		}
		if entry.Status != ReservationStatusReady {
			return nil, ErrReservationNotReady
		}
		return []eventsv1.Event{
			eventsv1.ReservationClaimed{
				CopyID:        cmd.CopyID,
				ReservationID: cmd.ReservationID,
				LoanID:        cmd.LoanID,
				PatronID:      cmd.PatronID,
				ClaimedAt:     cmd.ClaimedAt,
			},
		}, nil
	}
	return nil, ErrReservationNotFound
}
