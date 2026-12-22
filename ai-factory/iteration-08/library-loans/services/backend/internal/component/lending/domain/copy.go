package domain

import (
	"time"

	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// CopyStatus is the circulation status of a copy.
type CopyStatus string

// Supported copy statuses.
const (
	CopyStatusAvailable  CopyStatus = "available"
	CopyStatusCheckedOut CopyStatus = "checked_out"
	CopyStatusReserved   CopyStatus = "reserved"
)

// Copy is the copy aggregate state.
type Copy struct {
	CopyID                  string
	ISBN                    string
	Title                   string
	DailyLateFeeCents       int64
	MaxLoanDays             int64
	Status                  CopyStatus
	BorrowerPatronID        string
	CheckoutRef             string
	DueAt                   time.Time
	LastReturnRef           string
	Reservations            []Reservation
	ReadyReservationID      string
	ReadyPatronID           string
	CancelledReservationIDs []string
}

// CopyEvent is the sealed set of domain events emitted by the Copy aggregate.
type CopyEvent interface {
	EventName() string
}

// Exists reports whether the copy has been registered.
func (c Copy) Exists() bool {
	return c.Status != ""
}

// InitialCopy returns the initial state for a copy stream that has not been registered.
func InitialCopy(id string) Copy {
	return Copy{CopyID: id}
}

// EvolveCopy folds a CopyEvent into the current copy state.
func EvolveCopy(state Copy, event CopyEvent) Copy {
	switch ev := event.(type) {
	case v1.CopyRegistered:
		state.CopyID = ev.CopyID
		state.ISBN = ev.ISBN
		state.Title = ev.Title
		state.DailyLateFeeCents = ev.DailyLateFeeCents
		state.MaxLoanDays = ev.MaxLoanDays
		state.Status = CopyStatusAvailable
	case v1.CopyCheckedOut:
		state.Status = CopyStatusCheckedOut
		state.BorrowerPatronID = ev.PatronID
		state.CheckoutRef = ev.CheckoutRef
		state.DueAt = ev.DueAt
	case v1.LoanReturnedOnTime:
		clearLoan(&state, ev.ReturnRef)
	case v1.LoanReturnedLate:
		clearLoan(&state, ev.ReturnRef)
	case v1.CopyReserved:
		state.Reservations = append(state.Reservations, Reservation{
			ReservationID: ev.ReservationID,
			PatronID:      ev.PatronID,
			ReservedAt:    ev.ReservedAt,
			QueuePosition: ev.QueuePosition,
		})
	case v1.ReservationCancelled:
		removeQueuedReservation(&state, ev.ReservationID)
		if !containsString(state.CancelledReservationIDs, ev.ReservationID) {
			state.CancelledReservationIDs = append(state.CancelledReservationIDs, ev.ReservationID)
		}
		if state.ReadyReservationID == ev.ReservationID {
			state.ReadyReservationID = ""
			state.ReadyPatronID = ""
			state.Status = CopyStatusAvailable
		}
	case v1.ReservationReady:
		if len(state.Reservations) > 0 {
			head := state.Reservations[0]
			state.Reservations = state.Reservations[1:]
			state.ReadyReservationID = head.ReservationID
			state.ReadyPatronID = head.PatronID
		} else {
			state.ReadyReservationID = ev.ReservationID
			state.ReadyPatronID = ev.PatronID
		}
		state.Status = CopyStatusReserved
	case v1.ReservationClaimed:
		state.ReadyReservationID = ""
		state.ReadyPatronID = ""
	}
	return state
}

func removeQueuedReservation(state *Copy, reservationID string) {
	if len(state.Reservations) == 0 {
		return
	}
	remaining := make([]Reservation, 0, len(state.Reservations))
	for _, reservation := range state.Reservations {
		if reservation.ReservationID != reservationID {
			remaining = append(remaining, reservation)
		}
	}
	state.Reservations = remaining
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func clearLoan(state *Copy, returnRef string) {
	state.Status = CopyStatusAvailable
	state.BorrowerPatronID = ""
	state.CheckoutRef = ""
	state.DueAt = time.Time{}
	state.LastReturnRef = returnRef
}
