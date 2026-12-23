package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type CopyStatus string

const (
	CopyStatusAvailable   CopyStatus = "available"
	CopyStatusOnLoan      CopyStatus = "on_loan"
	CopyStatusQuarantined CopyStatus = "quarantined"
)

// CopyState is the current state of a physical copy aggregate.
type CopyState struct {
	ID           string
	Exists       bool
	Title        string
	ISBN         *string
	Status       CopyStatus
	AddedAt      time.Time
	ActiveLoanID string
}

func InitialCopy(id string) CopyState {
	return CopyState{ID: id}
}

func EvolveCopy(state CopyState, event eventsv1.Event) CopyState {
	switch ev := event.(type) {
	case eventsv1.CopyAdded:
		state.Exists = true
		state.Title = ev.Title
		state.ISBN = ev.ISBN
		state.Status = CopyStatusAvailable
		state.AddedAt = ev.AddedAt
	case eventsv1.CopyMarkedOnLoan:
		state.Status = CopyStatusOnLoan
		state.ActiveLoanID = ev.LoanID
	case eventsv1.CopyRestocked:
		state.Status = CopyStatusAvailable
		state.ActiveLoanID = ""
	case eventsv1.CopyQuarantined:
		state.Status = CopyStatusQuarantined
		state.ActiveLoanID = ""
	}
	return state
}
