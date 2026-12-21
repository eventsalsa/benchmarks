package domain

import eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"

// CancelReservation cancels a patron's active reservation.
type CancelReservation struct {
	CopyID        string
	ReservationID string
	PatronID      string
	CancelledAt   string
}

// DecideCancelReservation validates the cancellation, rejects missing or
// mismatched reservations, preserves cancellation idempotency, and emits
// ReservationCancelled for queued or ready reservations.
func DecideCancelReservation(state ReservationQueueState, cmd CancelReservation) ([]eventsv1.Event, error) {
	if err := validateCopyID(cmd.CopyID); err != nil {
		return nil, err
	}
	if err := validateReservationID(cmd.ReservationID); err != nil {
		return nil, err
	}
	if err := validatePatronID(cmd.PatronID); err != nil {
		return nil, err
	}
	if _, err := parseTimestamp(cmd.CancelledAt); err != nil {
		return nil, err
	}
	for _, entry := range state.Entries {
		if entry.ReservationID != cmd.ReservationID {
			continue
		}
		if entry.PatronID != cmd.PatronID {
			return nil, ErrWrongReservationPatron
		}
		switch entry.Status {
		case ReservationStatusClaimed:
			return nil, ErrReservationAlreadyClaimed
		case ReservationStatusCancelled:
			return nil, nil
		case ReservationStatusQueued, ReservationStatusReady:
			return []eventsv1.Event{
				eventsv1.ReservationCancelled{
					CopyID:        cmd.CopyID,
					ReservationID: cmd.ReservationID,
					PatronID:      cmd.PatronID,
					CancelledAt:   cmd.CancelledAt,
				},
			}, nil
		}
	}
	return nil, ErrReservationNotFound
}
