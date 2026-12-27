package domain

import (
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/loans/domain/events/v1"
)

const (
	// StandardLoanDuration is the standard 14-day loan period.
	StandardLoanDuration = 14 * 24 * time.Hour
	// MaxActiveLoansPerPatron is the maximum concurrent active loans allowed per patron.
	MaxActiveLoansPerPatron = 5
)

// LoanStatus represents the lifecycle status of a Loan.
type LoanStatus string

const (
	LoanStatusUnknown  LoanStatus = ""
	LoanStatusActive   LoanStatus = "active"
	LoanStatusReturned LoanStatus = "returned"
)

// Loan is the pure state of the Loan aggregate.
type Loan struct {
	ID           string
	PatronID     string
	CopyID       string
	Status       LoanStatus
	CheckedOutAt time.Time
	DueAt        time.Time
	ReturnedAt   *time.Time
	OverdueDays  int64
	Damaged      bool
}

// InitialLoan returns the empty initial state for a Loan aggregate.
func InitialLoan(id string) Loan {
	return Loan{ID: id}
}

// EvolveLoan applies a domain event to a Loan state.
func EvolveLoan(s Loan, ev any) Loan {
	switch e := ev.(type) {
	case eventsv1.CopyCheckedOut:
		s.ID = e.LoanID
		s.PatronID = e.PatronID
		s.CopyID = e.CopyID
		s.Status = LoanStatusActive
		s.CheckedOutAt = e.CheckedOutAt.UTC()
		s.DueAt = e.DueAt.UTC()
		s.ReturnedAt = nil
		s.OverdueDays = 0
		s.Damaged = false
	case eventsv1.CopyReturned:
		ret := e.ReturnedAt.UTC()
		s.Status = LoanStatusReturned
		s.ReturnedAt = &ret
		s.OverdueDays = e.OverdueDays
		s.Damaged = e.Damaged
	}
	return s
}

// PatronEligibility is the replicated eligibility aggregate inside loans.
type PatronEligibility struct {
	PatronID  string
	Status    string
	UpdatedAt time.Time
}

// InitialPatronEligibility returns an empty PatronEligibility state.
func InitialPatronEligibility(id string) PatronEligibility {
	return PatronEligibility{PatronID: id}
}

// EvolvePatronEligibility applies PatronEligibilitySynced to state.
func EvolvePatronEligibility(s PatronEligibility, ev any) PatronEligibility {
	if e, ok := ev.(eventsv1.PatronEligibilitySynced); ok {
		s.PatronID = e.PatronID
		s.Status = e.Status
		s.UpdatedAt = e.UpdatedAt.UTC()
	}
	return s
}

// CopyAvailability is the replicated availability aggregate inside loans.
type CopyAvailability struct {
	CopyID    string
	Status    string
	UpdatedAt time.Time
}

// InitialCopyAvailability returns an empty CopyAvailability state.
func InitialCopyAvailability(id string) CopyAvailability {
	return CopyAvailability{CopyID: id}
}

// EvolveCopyAvailability applies CopyAvailabilitySynced to state.
func EvolveCopyAvailability(s CopyAvailability, ev any) CopyAvailability {
	if e, ok := ev.(eventsv1.CopyAvailabilitySynced); ok {
		s.CopyID = e.CopyID
		s.Status = e.Status
		s.UpdatedAt = e.UpdatedAt.UTC()
	}
	return s
}
