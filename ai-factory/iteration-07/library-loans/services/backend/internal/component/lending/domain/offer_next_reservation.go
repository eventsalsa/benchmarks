package domain

import eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"

// OfferNextReservation promotes the next queued reservation after a return or
// reports that the queue is empty.
type OfferNextReservation struct {
	CopyID    string
	LoanID    string
	CheckedAt string
}

// DecideOfferNextReservation promotes the earliest queued entry to ready when
// no entry is already ready, is a no-op when a ready entry exists, and emits
// ReservationQueueEmpty when there is no queued entry.
func DecideOfferNextReservation(state ReservationQueueState, cmd OfferNextReservation) ([]eventsv1.Event, error) {
	if err := validateCopyID(cmd.CopyID); err != nil {
		return nil, err
	}
	if err := validateLoanID(cmd.LoanID); err != nil {
		return nil, err
	}
	if _, err := parseTimestamp(cmd.CheckedAt); err != nil {
		return nil, err
	}
	for _, entry := range state.Entries {
		if entry.Status == ReservationStatusReady {
			return nil, nil
		}
	}
	var next *ReservationQueueEntry
	for i := range state.Entries {
		entry := &state.Entries[i]
		if entry.Status != ReservationStatusQueued {
			continue
		}
		if next == nil || entry.Position < next.Position {
			next = entry
		}
	}
	if next == nil {
		return []eventsv1.Event{
			eventsv1.ReservationQueueEmpty{
				CopyID:    cmd.CopyID,
				LoanID:    cmd.LoanID,
				CheckedAt: cmd.CheckedAt,
			},
		}, nil
	}
	return []eventsv1.Event{
		eventsv1.ReservationReady{
			CopyID:        cmd.CopyID,
			ReservationID: next.ReservationID,
			PatronID:      next.PatronID,
			ReadyAt:       cmd.CheckedAt,
		},
	}, nil
}
