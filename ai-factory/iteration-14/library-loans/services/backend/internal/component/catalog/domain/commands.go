package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
)

// RegisterCopy registers a new available physical book copy.
type RegisterCopy struct {
	CopyID       string
	ISBN         string
	Title        string
	Author       string
	Branch       string
	RegisteredAt time.Time
}

// MarkCopyCheckedOut marks an available copy as checked out.
type MarkCopyCheckedOut struct {
	CopyID     string
	LoanID     string
	OccurredAt time.Time
}

// RestockCopy marks a returned intact copy back to available.
type RestockCopy struct {
	CopyID     string
	LoanID     string
	OccurredAt time.Time
}

// QuarantineCopy marks a copy as quarantined.
type QuarantineCopy struct {
	CopyID     string
	LoanID     *string
	Reason     string
	OccurredAt time.Time
}

// ReleaseCopyFromQuarantine transitions a quarantined copy back to available.
type ReleaseCopyFromQuarantine struct {
	CopyID     string
	OccurredAt time.Time
}

// RetireCopy permanently retires a non-checked-out copy.
type RetireCopy struct {
	CopyID     string
	Reason     string
	OccurredAt time.Time
}

// DecideRegisterCopy validates and emits CopyRegistered.
func DecideRegisterCopy(s Copy, cmd RegisterCopy) ([]any, error) {
	if s.Status != StatusUnknown {
		return nil, ErrCopyAlreadyExists
	}
	id := strings.TrimSpace(cmd.CopyID)
	isbn := strings.TrimSpace(cmd.ISBN)
	title := strings.TrimSpace(cmd.Title)
	author := strings.TrimSpace(cmd.Author)
	branch := strings.TrimSpace(cmd.Branch)
	if id == "" || isbn == "" || title == "" || author == "" || branch == "" || cmd.RegisteredAt.IsZero() {
		return nil, ErrInvalidCopyDetails
	}
	return []any{eventsv1.CopyRegistered{
		CopyID:       id,
		ISBN:         isbn,
		Title:        title,
		Author:       author,
		Branch:       branch,
		RegisteredAt: cmd.RegisteredAt.UTC(),
	}}, nil
}

// DecideMarkCopyCheckedOut validates and emits CopyCheckedOut.
func DecideMarkCopyCheckedOut(s Copy, cmd MarkCopyCheckedOut) ([]any, error) {
	if s.Status == StatusUnknown {
		return nil, ErrCopyNotFound
	}
	if s.Status == StatusCheckedOut && s.CurrentLoanID != nil && *s.CurrentLoanID == cmd.LoanID {
		return nil, nil // idempotent duplicate delivery
	}
	if s.Status != StatusAvailable {
		return nil, ErrCopyNotAvailable
	}
	return []any{eventsv1.CopyCheckedOut{
		CopyID:     s.ID,
		LoanID:     cmd.LoanID,
		OccurredAt: cmd.OccurredAt.UTC(),
	}}, nil
}

// DecideRestockCopy validates and emits CopyRestocked.
func DecideRestockCopy(s Copy, cmd RestockCopy) ([]any, error) {
	if s.Status == StatusUnknown {
		return nil, ErrCopyNotFound
	}
	if s.Status == StatusRetired {
		return nil, ErrCopyRetired
	}
	if s.Status == StatusAvailable && s.CurrentLoanID == nil {
		return nil, nil // idempotent duplicate delivery
	}
	return []any{eventsv1.CopyRestocked{
		CopyID:     s.ID,
		LoanID:     cmd.LoanID,
		OccurredAt: cmd.OccurredAt.UTC(),
	}}, nil
}

// DecideQuarantineCopy validates and emits CopyQuarantined.
func DecideQuarantineCopy(s Copy, cmd QuarantineCopy) ([]any, error) {
	if s.Status == StatusUnknown {
		return nil, ErrCopyNotFound
	}
	if s.Status == StatusRetired {
		return nil, ErrCopyRetired
	}
	if s.Status == StatusQuarantined {
		return nil, nil // idempotent duplicate delivery
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		reason = "returned damaged"
	}
	return []any{eventsv1.CopyQuarantined{
		CopyID:     s.ID,
		LoanID:     cmd.LoanID,
		Reason:     reason,
		OccurredAt: cmd.OccurredAt.UTC(),
	}}, nil
}

// DecideReleaseCopyFromQuarantine validates and emits CopyReleasedFromQuarantine.
func DecideReleaseCopyFromQuarantine(s Copy, cmd ReleaseCopyFromQuarantine) ([]any, error) {
	if s.Status == StatusUnknown {
		return nil, ErrCopyNotFound
	}
	if s.Status != StatusQuarantined {
		return nil, ErrCopyNotQuarantined
	}
	return []any{eventsv1.CopyReleasedFromQuarantine{
		CopyID:     s.ID,
		OccurredAt: cmd.OccurredAt.UTC(),
	}}, nil
}

// DecideRetireCopy validates and emits CopyRetired.
func DecideRetireCopy(s Copy, cmd RetireCopy) ([]any, error) {
	switch s.Status {
	case StatusUnknown:
		return nil, ErrCopyNotFound
	case StatusCheckedOut:
		return nil, ErrCopyCheckedOut
	case StatusRetired:
		return nil, ErrCopyAlreadyRetired
	case StatusAvailable, StatusQuarantined:
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		return nil, ErrInvalidCopyDetails
	}
	return []any{eventsv1.CopyRetired{
		CopyID:     s.ID,
		Reason:     reason,
		OccurredAt: cmd.OccurredAt.UTC(),
	}}, nil
}
