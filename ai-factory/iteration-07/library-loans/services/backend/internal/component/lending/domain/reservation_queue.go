package domain

import eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"

// ReservationStatus describes a reservation's lifecycle state in a copy queue.
type ReservationStatus string

const (
	ReservationStatusQueued    ReservationStatus = "queued"
	ReservationStatusReady     ReservationStatus = "ready"
	ReservationStatusClaimed   ReservationStatus = "claimed"
	ReservationStatusCancelled ReservationStatus = "cancelled"
)

// ReservationQueueEntry is one reservation held in a copy's FIFO queue.
type ReservationQueueEntry struct {
	ReservationID string            `json:"reservation_id"`
	PatronID      string            `json:"patron_id"`
	Status        ReservationStatus `json:"status"`
	Position      int64             `json:"position"`
	LoanID        string            `json:"loan_id,omitempty"`
	PlacedAt      string            `json:"placed_at"`
	ReadyAt       string            `json:"ready_at,omitempty"`
	ClaimedAt     string            `json:"claimed_at,omitempty"`
	CancelledAt   string            `json:"cancelled_at,omitempty"`
}

// ReservationQueueState is the folded state of the ReservationQueue aggregate,
// scoped to one copy.
type ReservationQueueState struct {
	ID      string                  `json:"id"`
	Entries []ReservationQueueEntry `json:"entries"`
}

// ReadyReservation identifies the ready reservation holding a copy so checkout
// can validate the claiming patron and reservation identifier.
type ReadyReservation struct {
	ReservationID string
	PatronID      string
}

// InitialReservationQueue returns the empty aggregate state for a copy ID.
func InitialReservationQueue(id string) ReservationQueueState {
	return ReservationQueueState{ID: id, Entries: []ReservationQueueEntry{}}
}

// EvolveQueue folds a domain event into ReservationQueue state.
func EvolveQueue(state ReservationQueueState, event eventsv1.Event) ReservationQueueState {
	switch ev := event.(type) {
	case eventsv1.ReservationPlaced:
		entries := make([]ReservationQueueEntry, len(state.Entries), len(state.Entries)+1)
		copy(entries, state.Entries)
		entries = append(entries, ReservationQueueEntry{
			ReservationID: ev.ReservationID,
			PatronID:      ev.PatronID,
			Status:        ReservationStatusQueued,
			Position:      ev.Position,
			PlacedAt:      ev.PlacedAt,
		})
		state.Entries = entries
	case eventsv1.ReservationCancelled:
		state.Entries = updateReservationEntry(state.Entries, ev.ReservationID, func(entry ReservationQueueEntry) ReservationQueueEntry {
			entry.Status = ReservationStatusCancelled
			entry.CancelledAt = ev.CancelledAt
			return entry
		})
	case eventsv1.ReservationReady:
		state.Entries = updateReservationEntry(state.Entries, ev.ReservationID, func(entry ReservationQueueEntry) ReservationQueueEntry {
			entry.Status = ReservationStatusReady
			entry.ReadyAt = ev.ReadyAt
			return entry
		})
	case eventsv1.ReservationClaimed:
		state.Entries = updateReservationEntry(state.Entries, ev.ReservationID, func(entry ReservationQueueEntry) ReservationQueueEntry {
			entry.Status = ReservationStatusClaimed
			entry.LoanID = ev.LoanID
			entry.ClaimedAt = ev.ClaimedAt
			return entry
		})
	}
	return state
}

func updateReservationEntry(
	entries []ReservationQueueEntry,
	reservationID string,
	update func(ReservationQueueEntry) ReservationQueueEntry,
) []ReservationQueueEntry {
	idx := -1
	for i := range entries {
		if entries[i].ReservationID == reservationID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return entries
	}
	updated := make([]ReservationQueueEntry, len(entries))
	copy(updated, entries)
	updated[idx] = update(updated[idx])
	return updated
}
