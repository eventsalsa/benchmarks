package domain

import (
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// Loan status and condition constants.
const (
	LoanStatusActive   = "active"
	LoanStatusReturned = "returned"

	ConditionIntact  = "intact"
	ConditionDamaged = "damaged"

	DefaultLoanDuration = 14 * 24 * time.Hour
)

// Loan holds the state of a Loan aggregate.
type Loan struct {
	LoanID          string
	PatronID        string
	CopyID          string
	Status          string
	CheckedOutAt    time.Time
	DueAt           time.Time
	ReturnedAt      *time.Time
	ReturnCondition string
	OverdueDays     int64
	Notes           string
	Exists          bool
}

// CheckoutCopy command intent.
type CheckoutCopy struct {
	LoanID       string
	PatronID     string
	CopyID       string
	CheckedOutAt time.Time
	DueAt        time.Time
}

// ReturnCopy command intent.
type ReturnCopy struct {
	LoanID     string
	Condition  string
	Notes      string
	ReturnedAt time.Time
}

// InitialLoan returns an empty initial Loan state.
func InitialLoan(id string) Loan {
	return Loan{LoanID: id}
}

// EvolveLoan applies a domain event to Loan state.
func EvolveLoan(s Loan, ev any) Loan {
	switch e := ev.(type) {
	case events.LoanCheckedOut:
		s.LoanID = e.LoanID
		s.PatronID = e.PatronID
		s.CopyID = e.CopyID
		s.Status = LoanStatusActive
		s.CheckedOutAt = e.CheckedOutAt
		s.DueAt = e.DueAt
		s.ReturnedAt = nil
		s.ReturnCondition = ""
		s.OverdueDays = 0
		s.Notes = ""
		s.Exists = true
	case events.LoanReturned:
		s.Status = LoanStatusReturned
		rt := e.ReturnedAt
		s.ReturnedAt = &rt
		s.ReturnCondition = e.Condition
		s.OverdueDays = e.OverdueDays
		if e.Notes != nil {
			s.Notes = *e.Notes
		}
	}
	return s
}

// ComputeOverdueDays calculates ceil((returnedAt - dueAt) / 24h) using exact integer math,
// returning 0 when on time.
func ComputeOverdueDays(dueAt, returnedAt time.Time) int64 {
	if !returnedAt.After(dueAt) {
		return 0
	}
	const day = 24 * time.Hour
	diff := returnedAt.Sub(dueAt)
	days := int64(diff / day)
	if diff%day != 0 {
		days++
	}
	return days
}

// DecideCheckoutCopy validates loan input and emits LoanCheckedOut.
// Note: patron standing eligibility, copy availability, and active-loan uniqueness
// are enforced inside the persistence transaction alongside this pure decider.
func DecideCheckoutCopy(s Loan, cmd CheckoutCopy) ([]any, error) {
	if s.Exists {
		return nil, ErrCopyAlreadyCheckedOut
	}
	if strings.TrimSpace(cmd.LoanID) == "" ||
		strings.TrimSpace(cmd.PatronID) == "" ||
		strings.TrimSpace(cmd.CopyID) == "" ||
		cmd.CheckedOutAt.IsZero() {
		return nil, ErrInvalidLoanInput
	}
	checkedOutAt := cmd.CheckedOutAt.UTC()
	dueAt := cmd.DueAt.UTC()
	if cmd.DueAt.IsZero() {
		dueAt = checkedOutAt.Add(DefaultLoanDuration)
	}
	if !dueAt.After(checkedOutAt) {
		return nil, ErrInvalidLoanInput
	}
	return []any{events.LoanCheckedOut{
		LoanID:       cmd.LoanID,
		PatronID:     cmd.PatronID,
		CopyID:       cmd.CopyID,
		CheckedOutAt: checkedOutAt,
		DueAt:        dueAt,
	}}, nil
}

// DecideReturnCopy validates return condition/timing and emits LoanReturned.
func DecideReturnCopy(s Loan, cmd ReturnCopy) ([]any, error) {
	if !s.Exists {
		return nil, ErrLoanNotFound
	}
	if s.Status == LoanStatusReturned {
		return nil, ErrLoanAlreadyReturned
	}
	cond := strings.ToLower(strings.TrimSpace(cmd.Condition))
	if cond != ConditionIntact && cond != ConditionDamaged {
		return nil, ErrInvalidReturnCondition
	}
	if cmd.ReturnedAt.IsZero() {
		return nil, ErrInvalidLoanInput
	}
	returnedAt := cmd.ReturnedAt.UTC()
	if returnedAt.Before(s.CheckedOutAt) {
		return nil, ErrInvalidLoanInput
	}
	overdueDays := ComputeOverdueDays(s.DueAt, returnedAt)
	var notes *string
	if trimmed := strings.TrimSpace(cmd.Notes); trimmed != "" {
		notes = &trimmed
	}
	return []any{events.LoanReturned{
		LoanID:      s.LoanID,
		PatronID:    s.PatronID,
		CopyID:      s.CopyID,
		ReturnedAt:  returnedAt,
		DueAt:       s.DueAt,
		Condition:   cond,
		OverdueDays: overdueDays,
		Notes:       notes,
	}}, nil
}

// EventName returns the canonical domain event name matching lending.choreo.
func EventName(ev any) string {
	switch ev.(type) {
	case events.LoanCheckedOut:
		return "LoanCheckedOut"
	case events.LoanReturned:
		return "LoanReturned"
	case events.PatronStandingRegistered:
		return "PatronStandingRegistered"
	case events.PatronStandingSuspended:
		return "PatronStandingSuspended"
	case events.PatronStandingReinstated:
		return "PatronStandingReinstated"
	case events.PatronStandingClosed:
		return "PatronStandingClosed"
	case events.CopyRegisteredAvailable:
		return "CopyRegisteredAvailable"
	case events.CopyMarkedAvailable:
		return "CopyMarkedAvailable"
	case events.CopyMarkedUnavailable:
		return "CopyMarkedUnavailable"
	default:
		return ""
	}
}
