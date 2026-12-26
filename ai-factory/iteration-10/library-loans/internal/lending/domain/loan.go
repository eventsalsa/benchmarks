package domain

import (
	"strings"
	"time"

	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

type LoanStatus string

const (
	LoanStatusUnknown  LoanStatus = ""
	LoanStatusActive   LoanStatus = "active"
	LoanStatusReturned LoanStatus = "returned"
)

type LoanState struct {
	ID          string
	CopyID      string
	PatronID    string
	Status      LoanStatus
	BorrowedAt  time.Time
	DueAt       time.Time
	ReturnedAt  *time.Time
	Condition   string
	OverdueDays int64
	Version     int64
}

func InitialLoan(id string) LoanState {
	return LoanState{ID: id}
}

func EvolveLoan(state LoanState, event any) LoanState {
	switch ev := event.(type) {
	case eventsv1.LoanOpened:
		state.ID = ev.LoanID
		state.CopyID = ev.CopyID
		state.PatronID = ev.PatronID
		state.Status = LoanStatusActive
		state.BorrowedAt = ev.BorrowedAt
		state.DueAt = ev.DueAt
		state.ReturnedAt = nil
		state.Condition = ""
		state.OverdueDays = 0
		state.Version++
	case eventsv1.LoanReturned:
		returnedAt := ev.ReturnedAt
		state.Status = LoanStatusReturned
		state.ReturnedAt = &returnedAt
		state.Condition = ev.Condition
		state.OverdueDays = ev.OverdueDays
		state.Version++
	}
	return state
}

type OpenLoan struct {
	LoanID     string
	CopyID     string
	PatronID   string
	BorrowedAt time.Time
	DueAt      *time.Time
}

func DecideOpenLoan(state LoanState, cmd OpenLoan) ([]any, error) {
	loanID := strings.TrimSpace(cmd.LoanID)
	copyID := strings.TrimSpace(cmd.CopyID)
	patronID := strings.TrimSpace(cmd.PatronID)
	if loanID == "" || copyID == "" || patronID == "" || containsNul(loanID, copyID, patronID) {
		return nil, ErrInvalidLoanInput
	}
	borrowedAt := cmd.BorrowedAt.UTC()
	var dueAt time.Time
	if cmd.DueAt == nil || cmd.DueAt.IsZero() {
		dueAt = borrowedAt.Add(DefaultLoanDuration)
	} else {
		dueAt = cmd.DueAt.UTC()
		if !dueAt.After(borrowedAt) {
			return nil, ErrInvalidLoanInput
		}
	}
	if state.Status == LoanStatusActive {
		if state.CopyID == copyID && state.PatronID == patronID {
			return nil, nil
		}
		return nil, ErrCopyNotAvailable
	}
	if state.Status == LoanStatusReturned {
		return nil, ErrLoanAlreadyReturned
	}
	return []any{eventsv1.LoanOpened{
		LoanID:     loanID,
		CopyID:     copyID,
		PatronID:   patronID,
		BorrowedAt: borrowedAt,
		DueAt:      dueAt,
	}}, nil
}

type ReturnLoan struct {
	LoanID     string
	Condition  string
	ReturnedAt time.Time
}

func DecideReturnLoan(state LoanState, cmd ReturnLoan) ([]any, error) {
	if state.Status == LoanStatusUnknown {
		return nil, ErrLoanNotFound
	}
	if state.Status == LoanStatusReturned {
		return nil, ErrLoanAlreadyReturned
	}
	condition := strings.ToLower(strings.TrimSpace(cmd.Condition))
	if !IsValidCondition(condition) {
		return nil, ErrInvalidReturnCondition
	}
	returnedAt := cmd.ReturnedAt.UTC()
	overdueDays := CalculateOverdueDays(state.DueAt, returnedAt)
	return []any{eventsv1.LoanReturned{
		LoanID:      state.ID,
		CopyID:      state.CopyID,
		PatronID:    state.PatronID,
		DueAt:       state.DueAt,
		ReturnedAt:  returnedAt,
		Condition:   condition,
		OverdueDays: overdueDays,
	}}, nil
}
