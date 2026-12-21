package domain

import (
	"time"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

type CopyStatus string

const (
	CopyStatusUnknown    CopyStatus = ""
	CopyStatusAvailable  CopyStatus = "available"
	CopyStatusCheckedOut CopyStatus = "checked_out"
	CopyStatusReserved   CopyStatus = "reserved"
)

type ReservationStatus string

const (
	ReservationStatusWaiting   ReservationStatus = "waiting"
	ReservationStatusReady     ReservationStatus = "ready"
	ReservationStatusCancelled ReservationStatus = "cancelled"
	ReservationStatusFulfilled ReservationStatus = "fulfilled"
)

type Event interface {
	EventName() string
}

type LoanRecord struct {
	LoanID       string
	PatronID     string
	CheckedOutAt time.Time
	DueAt        time.Time
	ReturnedAt   time.Time
}

func (l LoanRecord) IsReturned() bool {
	return !l.ReturnedAt.IsZero()
}

type ReservationRecord struct {
	ReservationID string
	CopyID        string
	PatronID      string
	Status        ReservationStatus
	QueuePosition int64
	ReservedAt    time.Time
	ReadyAt       time.Time
	CancelledAt   time.Time
	FulfilledAt   time.Time
}

func (r ReservationRecord) IsActive() bool {
	return r.Status == ReservationStatusWaiting || r.Status == ReservationStatusReady
}

type Copy struct {
	CopyID       string
	Title        string
	ISBN         string
	Status       CopyStatus
	ActiveLoanID string
	Loans        map[string]LoanRecord
	Reservations map[string]ReservationRecord
	Version      int64
}

type Decider struct{}

func (Decider) Initial(id string) Copy {
	return Copy{CopyID: id, Reservations: map[string]ReservationRecord{}}
}

func (Decider) Evolve(state Copy, event Event) Copy {
	switch e := event.(type) {
	case eventsv1.CopyRegistered:
		return Copy{
			CopyID:       e.CopyID,
			Title:        e.Title,
			ISBN:         e.ISBN,
			Status:       CopyStatusAvailable,
			Loans:        state.Loans,
			Reservations: state.Reservations,
			Version:      state.Version,
		}
	case eventsv1.CopyCheckedOut:
		loans := cloneLoans(state.Loans)
		loans[e.LoanID] = LoanRecord{
			LoanID:       e.LoanID,
			PatronID:     e.PatronID,
			CheckedOutAt: parseEventTime(e.CheckedOutAt),
			DueAt:        parseEventTime(e.DueAt),
		}
		reservations := cloneReservations(state.Reservations)
		if head, ok := headReadyReservation(state); ok && head.PatronID == e.PatronID {
			head.Status = ReservationStatusFulfilled
			head.FulfilledAt = parseEventTime(e.CheckedOutAt)
			reservations[head.ReservationID] = head
		}
		return Copy{
			CopyID:       state.CopyID,
			Title:        state.Title,
			ISBN:         state.ISBN,
			Status:       CopyStatusCheckedOut,
			ActiveLoanID: e.LoanID,
			Loans:        loans,
			Reservations: reservations,
			Version:      state.Version,
		}
	case eventsv1.LoanReturned:
		loans := cloneLoans(state.Loans)
		record := loans[e.LoanID]
		record.ReturnedAt = parseEventTime(e.ReturnedAt)
		loans[e.LoanID] = record
		return Copy{
			CopyID:       state.CopyID,
			Title:        state.Title,
			ISBN:         state.ISBN,
			Status:       CopyStatusAvailable,
			ActiveLoanID: "",
			Loans:        loans,
			Reservations: state.Reservations,
			Version:      state.Version,
		}
	case eventsv1.LateFeeAssessed:
		return state
	case eventsv1.CopyReserved:
		reservations := cloneReservations(state.Reservations)
		reservations[e.ReservationID] = ReservationRecord{
			ReservationID: e.ReservationID,
			CopyID:        e.CopyID,
			PatronID:      e.PatronID,
			Status:        ReservationStatusWaiting,
			QueuePosition: e.QueuePosition,
			ReservedAt:    parseEventTime(e.ReservedAt),
		}
		return Copy{
			CopyID:       state.CopyID,
			Title:        state.Title,
			ISBN:         state.ISBN,
			Status:       state.Status,
			ActiveLoanID: state.ActiveLoanID,
			Loans:        state.Loans,
			Reservations: reservations,
			Version:      state.Version,
		}
	case eventsv1.ReservationReady:
		reservations := cloneReservations(state.Reservations)
		record, exists := reservations[e.ReservationID]
		if !exists {
			record = ReservationRecord{
				ReservationID: e.ReservationID,
				CopyID:        e.CopyID,
				PatronID:      e.PatronID,
			}
		}
		record.Status = ReservationStatusReady
		record.ReadyAt = parseEventTime(e.ReadyAt)
		reservations[e.ReservationID] = record
		return Copy{
			CopyID:       state.CopyID,
			Title:        state.Title,
			ISBN:         state.ISBN,
			Status:       CopyStatusReserved,
			ActiveLoanID: state.ActiveLoanID,
			Loans:        state.Loans,
			Reservations: reservations,
			Version:      state.Version,
		}
	case eventsv1.ReservationCancelled:
		reservations := cloneReservations(state.Reservations)
		record, exists := reservations[e.ReservationID]
		previousStatus := record.Status
		if !exists {
			record = ReservationRecord{
				ReservationID: e.ReservationID,
				CopyID:        e.CopyID,
				PatronID:      e.PatronID,
			}
		}
		record.Status = ReservationStatusCancelled
		record.CancelledAt = parseEventTime(e.CancelledAt)
		reservations[e.ReservationID] = record
		status := state.Status
		if previousStatus == ReservationStatusReady {
			status = CopyStatusAvailable
		}
		return Copy{
			CopyID:       state.CopyID,
			Title:        state.Title,
			ISBN:         state.ISBN,
			Status:       status,
			ActiveLoanID: state.ActiveLoanID,
			Loans:        state.Loans,
			Reservations: reservations,
			Version:      state.Version,
		}
	default:
		return state
	}
}

func cloneLoans(source map[string]LoanRecord) map[string]LoanRecord {
	cloned := make(map[string]LoanRecord, len(source)+1)
	for id, record := range source {
		cloned[id] = record
	}
	return cloned
}

func cloneReservations(source map[string]ReservationRecord) map[string]ReservationRecord {
	cloned := make(map[string]ReservationRecord, len(source)+1)
	for id, record := range source {
		cloned[id] = record
	}
	return cloned
}

func headReadyReservation(state Copy) (ReservationRecord, bool) {
	return earliestReservation(state, ReservationStatusReady)
}

func headWaitingReservation(state Copy) (ReservationRecord, bool) {
	return earliestReservation(state, ReservationStatusWaiting)
}

func earliestReservation(state Copy, status ReservationStatus) (ReservationRecord, bool) {
	var head ReservationRecord
	found := false
	for _, record := range state.Reservations {
		if record.Status != status {
			continue
		}
		if !found || record.ReservedAt.Before(head.ReservedAt) ||
			(record.ReservedAt.Equal(head.ReservedAt) && record.ReservationID < head.ReservationID) {
			head = record
			found = true
		}
	}
	return head, found
}

func formatEventTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseEventTime(raw string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		parsed, _ = time.Parse(time.RFC3339, raw)
	}
	return parsed
}
