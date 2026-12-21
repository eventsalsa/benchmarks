package domain

import eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"

// ReserveCopy places a patron in a copy's reservation queue.
type ReserveCopy struct {
	CopyID        string
	ReservationID string
	PatronID      string
	PlacedAt      string
}

// DecideReserveCopy validates the reservation request, preserves active
// reservation idempotency, rejects duplicates/conflicts, and appends the
// reservation to the FIFO queue.
func DecideReserveCopy(state ReservationQueueState, cmd ReserveCopy) ([]eventsv1.Event, error) {
	if err := validateCopyID(cmd.CopyID); err != nil {
		return nil, err
	}
	if err := validateReservationID(cmd.ReservationID); err != nil {
		return nil, err
	}
	if err := validatePatronID(cmd.PatronID); err != nil {
		return nil, err
	}
	if _, err := parseTimestamp(cmd.PlacedAt); err != nil {
		return nil, err
	}
	for _, entry := range state.Entries {
		if entry.ReservationID != cmd.ReservationID {
			continue
		}
		if entry.PatronID != cmd.PatronID {
			return nil, ErrReservationConflict
		}
		if entry.Status == ReservationStatusQueued || entry.Status == ReservationStatusReady {
			return nil, nil
		}
		return nil, ErrReservationConflict
	}
	for _, entry := range state.Entries {
		if entry.PatronID == cmd.PatronID &&
			(entry.Status == ReservationStatusQueued || entry.Status == ReservationStatusReady) {
			return nil, ErrPatronAlreadyReserved
		}
	}
	var maxPosition int64
	for _, entry := range state.Entries {
		if entry.Position > maxPosition {
			maxPosition = entry.Position
		}
	}
	return []eventsv1.Event{
		eventsv1.ReservationPlaced{
			CopyID:        cmd.CopyID,
			ReservationID: cmd.ReservationID,
			PatronID:      cmd.PatronID,
			Position:      maxPosition + 1,
			PlacedAt:      cmd.PlacedAt,
		},
	}, nil
}
