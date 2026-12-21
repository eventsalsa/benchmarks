package domain

import eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain/events/v1"

// CopyStatus describes whether a registered copy is on the shelf or on loan.
type CopyStatus string

const (
	CopyStatusAvailable  CopyStatus = "available"
	CopyStatusCheckedOut CopyStatus = "checked_out"
)

// CopyState is the folded state of the Copy aggregate.
type CopyState struct {
	ID             string
	Registered     bool
	ISBN           string
	Title          string
	RegisteredAt   string
	Status         CopyStatus
	LoanID         string
	PatronID       string
	CheckedOutAt   string
	DueAt          string
	LastLoanID     string
	LastBorrowerID string
	ReturnedAt     string
}

// InitialCopy returns the empty aggregate state for a copy ID.
func InitialCopy(id string) CopyState {
	return CopyState{ID: id, Status: CopyStatusAvailable}
}

// EvolveCopy folds a domain event into Copy state.
func EvolveCopy(state CopyState, event eventsv1.Event) CopyState {
	switch ev := event.(type) {
	case eventsv1.CopyRegistered:
		state.Registered = true
		state.ISBN = ev.ISBN
		state.Title = ev.Title
		state.RegisteredAt = ev.RegisteredAt
		state.Status = CopyStatusAvailable
	case eventsv1.CopyCheckedOut:
		state.Status = CopyStatusCheckedOut
		state.LoanID = ev.LoanID
		state.PatronID = ev.PatronID
		state.CheckedOutAt = ev.CheckedOutAt
		state.DueAt = ev.DueAt
	case eventsv1.LoanReturned:
		state.Status = CopyStatusAvailable
		state.LoanID = ""
		state.PatronID = ""
		state.CheckedOutAt = ""
		state.DueAt = ""
		state.LastLoanID = ev.LoanID
		state.LastBorrowerID = ev.PatronID
		state.ReturnedAt = ev.ReturnedAt
	case eventsv1.LateReturnRecorded:
		// No additional Copy state; the event drives late-fee assessment.
	case eventsv1.ReservationClaimRequested:
		// No additional Copy state; the event drives reservation claiming.
	}
	return state
}
