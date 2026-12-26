package domain

import (
	"math"
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

type LoanStatus string

const (
	LoanStatusActive   LoanStatus = "active"
	LoanStatusReturned LoanStatus = "returned"
)

const DefaultLoanDuration = 14 * 24 * time.Hour

type Loan struct {
	ID           string
	PatronID     string
	CopyID       string
	Status       LoanStatus
	CheckedOutAt time.Time
	DueAt        time.Time
	ReturnedAt   time.Time
	Damaged      bool
	OverdueDays  int64
	Version      int64
}

func InitialLoan(id string) Loan {
	return Loan{ID: id}
}

func EvolveLoan(state Loan, event any) Loan {
	switch ev := event.(type) {
	case events.CopyCheckedOut:
		state.ID = ev.LoanID
		state.PatronID = ev.PatronID
		state.CopyID = ev.CopyID
		state.Status = LoanStatusActive
		state.CheckedOutAt = ev.CheckedOutAt
		state.DueAt = ev.DueAt
		state.Version++
	case events.CopyReturned:
		state.Status = LoanStatusReturned
		state.ReturnedAt = ev.ReturnedAt
		state.Damaged = ev.Damaged
		state.OverdueDays = ev.OverdueDays
		state.Version++
	}
	return state
}

type CheckoutCopy struct {
	LoanID       string
	PatronID     string
	CopyID       string
	CheckedOutAt time.Time
	DueAt        time.Time
}

func DecideCheckoutCopy(state Loan, cmd CheckoutCopy) ([]any, error) {
	if strings.TrimSpace(cmd.LoanID) == "" || strings.TrimSpace(cmd.PatronID) == "" || strings.TrimSpace(cmd.CopyID) == "" {
		return nil, ErrInvalidLoanPeriod
	}
	checkedOutAt := cmd.CheckedOutAt.UTC()
	dueAt := cmd.DueAt.UTC()
	if checkedOutAt.IsZero() || !dueAt.After(checkedOutAt) {
		return nil, ErrInvalidLoanPeriod
	}
	if state.Version > 0 {
		return nil, ErrCopyAlreadyChecked
	}
	return []any{
		events.CopyCheckedOut{
			LoanID:       cmd.LoanID,
			PatronID:     cmd.PatronID,
			CopyID:       cmd.CopyID,
			CheckedOutAt: checkedOutAt,
			DueAt:        dueAt,
		},
	}, nil
}

type ReturnCopy struct {
	LoanID     string
	ReturnedAt time.Time
	Damaged    bool
}

func ComputeOverdueDays(dueAt, returnedAt time.Time) int64 {
	diff := returnedAt.Sub(dueAt)
	if diff <= 0 {
		return 0
	}
	return int64(math.Ceil(diff.Hours() / 24.0))
}

func DecideReturnCopy(state Loan, cmd ReturnCopy) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrLoanNotFound
	}
	if state.Status == LoanStatusReturned {
		return nil, ErrLoanAlreadyReturned
	}
	returnedAt := cmd.ReturnedAt.UTC()
	if returnedAt.IsZero() {
		return nil, ErrInvalidLoanPeriod
	}
	return []any{
		events.CopyReturned{
			LoanID:      state.ID,
			PatronID:    state.PatronID,
			CopyID:      state.CopyID,
			ReturnedAt:  returnedAt,
			Damaged:     cmd.Damaged,
			OverdueDays: ComputeOverdueDays(state.DueAt, returnedAt),
		},
	}, nil
}
