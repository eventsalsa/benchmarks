package domain

import (
	"strings"
	"time"

	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

type CopyStatus string

const (
	CopyStatusUnknown     CopyStatus = ""
	CopyStatusAvailable   CopyStatus = "available"
	CopyStatusBorrowed    CopyStatus = "borrowed"
	CopyStatusQuarantined CopyStatus = "quarantined"
)

type CopyState struct {
	ID               string
	ISBN             string
	Title            string
	Author           string
	Status           CopyStatus
	ActiveLoanID     string
	QuarantineReason string
	RegisteredAt     time.Time
	UpdatedAt        time.Time
	Version          int64
}

func InitialCopy(id string) CopyState {
	return CopyState{ID: id}
}

func EvolveCopy(state CopyState, event any) CopyState {
	switch ev := event.(type) {
	case eventsv1.CopyRegistered:
		state.ID = ev.CopyID
		state.ISBN = ev.ISBN
		state.Title = ev.Title
		state.Author = ev.Author
		state.Status = CopyStatusAvailable
		state.ActiveLoanID = ""
		state.QuarantineReason = ""
		state.RegisteredAt = ev.RegisteredAt
		state.UpdatedAt = ev.RegisteredAt
		state.Version++
	case eventsv1.CopyBorrowed:
		state.Status = CopyStatusBorrowed
		state.ActiveLoanID = ev.LoanID
		state.QuarantineReason = ""
		state.UpdatedAt = ev.BorrowedAt
		state.Version++
	case eventsv1.CopyRestocked:
		state.Status = CopyStatusAvailable
		state.ActiveLoanID = ""
		state.QuarantineReason = ""
		state.UpdatedAt = ev.RestockedAt
		state.Version++
	case eventsv1.CopyQuarantined:
		state.Status = CopyStatusQuarantined
		state.ActiveLoanID = ""
		state.QuarantineReason = ev.Reason
		state.UpdatedAt = ev.QuarantinedAt
		state.Version++
	}
	return state
}

type RegisterCopy struct {
	CopyID       string
	ISBN         string
	Title        string
	Author       string
	RegisteredAt time.Time
}

func DecideRegisterCopy(state CopyState, cmd RegisterCopy) ([]any, error) {
	id := strings.TrimSpace(cmd.CopyID)
	isbn := strings.TrimSpace(cmd.ISBN)
	title := strings.TrimSpace(cmd.Title)
	author := strings.TrimSpace(cmd.Author)
	if id == "" || isbn == "" || title == "" || author == "" || containsNul(id, isbn, title, author) {
		return nil, ErrInvalidCopyInput
	}
	if state.Status != CopyStatusUnknown {
		return nil, ErrCopyAlreadyExists
	}
	return []any{eventsv1.CopyRegistered{
		CopyID:       id,
		ISBN:         isbn,
		Title:        title,
		Author:       author,
		RegisteredAt: cmd.RegisteredAt.UTC(),
	}}, nil
}

type MarkCopyBorrowed struct {
	CopyID     string
	LoanID     string
	BorrowedAt time.Time
}

func DecideMarkCopyBorrowed(state CopyState, cmd MarkCopyBorrowed) ([]any, error) {
	if state.Status == CopyStatusUnknown {
		return nil, ErrCopyNotFound
	}
	loanID := strings.TrimSpace(cmd.LoanID)
	if loanID == "" {
		return nil, ErrInvalidLoanInput
	}
	if state.Status == CopyStatusBorrowed && state.ActiveLoanID == loanID {
		return nil, nil
	}
	if state.Status != CopyStatusAvailable {
		return nil, ErrCopyNotAvailable
	}
	return []any{eventsv1.CopyBorrowed{
		CopyID:     state.ID,
		LoanID:     loanID,
		BorrowedAt: cmd.BorrowedAt.UTC(),
	}}, nil
}

type RestockCopy struct {
	CopyID      string
	LoanID      string
	RestockedAt time.Time
}

func DecideRestockCopy(state CopyState, cmd RestockCopy) ([]any, error) {
	if state.Status == CopyStatusUnknown {
		return nil, ErrCopyNotFound
	}
	loanID := strings.TrimSpace(cmd.LoanID)
	if loanID == "" {
		return nil, ErrInvalidLoanInput
	}
	if state.Status == CopyStatusAvailable && state.ActiveLoanID == "" {
		return nil, nil
	}
	if state.Status != CopyStatusBorrowed || state.ActiveLoanID != loanID {
		return nil, ErrCopyNotBorrowed
	}
	return []any{eventsv1.CopyRestocked{
		CopyID:      state.ID,
		LoanID:      loanID,
		RestockedAt: cmd.RestockedAt.UTC(),
	}}, nil
}

type QuarantineCopy struct {
	CopyID        string
	LoanID        string
	Reason        string
	QuarantinedAt time.Time
}

func DecideQuarantineCopy(state CopyState, cmd QuarantineCopy) ([]any, error) {
	if state.Status == CopyStatusUnknown {
		return nil, ErrCopyNotFound
	}
	loanID := strings.TrimSpace(cmd.LoanID)
	if loanID == "" {
		return nil, ErrInvalidLoanInput
	}
	if state.Status == CopyStatusQuarantined {
		return nil, nil
	}
	if state.Status != CopyStatusBorrowed || state.ActiveLoanID != loanID {
		return nil, ErrCopyNotBorrowed
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = DefaultDamageReason
	}
	return []any{eventsv1.CopyQuarantined{
		CopyID:        state.ID,
		LoanID:        loanID,
		Reason:        reason,
		QuarantinedAt: cmd.QuarantinedAt.UTC(),
	}}, nil
}
