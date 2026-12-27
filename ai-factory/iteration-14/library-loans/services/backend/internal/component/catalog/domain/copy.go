package domain

import (
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

// Status represents the lifecycle status of a catalog Copy.
type Status string

const (
	StatusUnknown     Status = ""
	StatusAvailable   Status = "available"
	StatusCheckedOut  Status = "checked_out"
	StatusQuarantined Status = "quarantined"
	StatusRetired     Status = "retired"
)

// Copy is the pure state of the Copy aggregate.
type Copy struct {
	ID            string
	ISBN          string
	Title         string
	Author        string
	Branch        string
	Status        Status
	CurrentLoanID *string
	Reason        *string
	RegisteredAt  time.Time
	UpdatedAt     time.Time
}

// InitialCopy returns the empty initial state for a Copy aggregate.
func InitialCopy(id string) Copy {
	return Copy{ID: id}
}

// EvolveCopy applies a domain event to a Copy state without side effects.
func EvolveCopy(s Copy, ev any) Copy {
	switch e := ev.(type) {
	case eventsv1.CopyRegistered:
		s.ID = e.CopyID
		s.ISBN = e.ISBN
		s.Title = e.Title
		s.Author = e.Author
		s.Branch = e.Branch
		s.Status = StatusAvailable
		s.CurrentLoanID = nil
		s.Reason = nil
		s.RegisteredAt = e.RegisteredAt.UTC()
		s.UpdatedAt = e.RegisteredAt.UTC()
	case eventsv1.CopyCheckedOut:
		loanID := e.LoanID
		s.Status = StatusCheckedOut
		s.CurrentLoanID = &loanID
		s.Reason = nil
		s.UpdatedAt = e.OccurredAt.UTC()
	case eventsv1.CopyRestocked:
		s.Status = StatusAvailable
		s.CurrentLoanID = nil
		s.Reason = nil
		s.UpdatedAt = e.OccurredAt.UTC()
	case eventsv1.CopyQuarantined:
		reason := e.Reason
		s.Status = StatusQuarantined
		s.CurrentLoanID = nil
		s.Reason = &reason
		s.UpdatedAt = e.OccurredAt.UTC()
	case eventsv1.CopyReleasedFromQuarantine:
		s.Status = StatusAvailable
		s.CurrentLoanID = nil
		s.Reason = nil
		s.UpdatedAt = e.OccurredAt.UTC()
	case eventsv1.CopyRetired:
		reason := e.Reason
		s.Status = StatusRetired
		s.CurrentLoanID = nil
		s.Reason = &reason
		s.UpdatedAt = e.OccurredAt.UTC()
	}
	return s
}
