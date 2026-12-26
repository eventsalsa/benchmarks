package domain

import (
	"strings"
	"time"

	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

type AuditEntryState struct {
	ID          string
	LoanID      string
	CopyID      string
	PatronID    string
	Condition   string
	OverdueDays int64
	RecordedAt  time.Time
	Exists      bool
	Version     int64
}

func InitialAuditEntry(id string) AuditEntryState {
	return AuditEntryState{ID: id}
}

func EvolveAuditEntry(state AuditEntryState, event any) AuditEntryState {
	if ev, ok := event.(eventsv1.AuditEntryRecorded); ok {
		state.ID = ev.AuditID
		state.LoanID = ev.LoanID
		state.CopyID = ev.CopyID
		state.PatronID = ev.PatronID
		state.Condition = ev.Condition
		state.OverdueDays = ev.OverdueDays
		state.RecordedAt = ev.RecordedAt
		state.Exists = true
		state.Version++
	}
	return state
}

type RecordAuditEntry struct {
	AuditID     string
	LoanID      string
	CopyID      string
	PatronID    string
	Condition   string
	OverdueDays int64
	RecordedAt  time.Time
}

func DecideRecordAuditEntry(state AuditEntryState, cmd RecordAuditEntry) ([]any, error) {
	auditID := strings.TrimSpace(cmd.AuditID)
	loanID := strings.TrimSpace(cmd.LoanID)
	copyID := strings.TrimSpace(cmd.CopyID)
	patronID := strings.TrimSpace(cmd.PatronID)
	condition := strings.ToLower(strings.TrimSpace(cmd.Condition))
	if auditID == "" || loanID == "" || copyID == "" || patronID == "" || !IsValidCondition(condition) || cmd.OverdueDays < 0 {
		return nil, ErrInvalidAuditEntryInput
	}
	if state.Exists {
		return nil, nil
	}
	return []any{eventsv1.AuditEntryRecorded{
		AuditID:     auditID,
		LoanID:      loanID,
		CopyID:      copyID,
		PatronID:    patronID,
		Condition:   condition,
		OverdueDays: cmd.OverdueDays,
		RecordedAt:  cmd.RecordedAt.UTC(),
	}}, nil
}
