package domain

import (
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/audit/domain/events/v1"
)

type AuditEntry struct {
	ID          string
	LoanID      string
	PatronID    string
	CopyID      string
	ReturnedAt  time.Time
	Damaged     bool
	OverdueDays int64
	RecordedAt  time.Time
	Version     int64
}

func InitialAuditEntry(id string) AuditEntry {
	return AuditEntry{ID: id}
}

func EvolveAuditEntry(state AuditEntry, event any) AuditEntry {
	if ev, ok := event.(events.ReturnAuditRecorded); ok {
		state.ID = ev.EntryID
		state.LoanID = ev.LoanID
		state.PatronID = ev.PatronID
		state.CopyID = ev.CopyID
		state.ReturnedAt = ev.ReturnedAt
		state.Damaged = ev.Damaged
		state.OverdueDays = ev.OverdueDays
		state.Version++
	}
	return state
}

type RecordReturnAudit struct {
	EntryID     string
	LoanID      string
	PatronID    string
	CopyID      string
	ReturnedAt  time.Time
	Damaged     bool
	OverdueDays int64
	RecordedAt  time.Time
}

func DecideRecordReturnAudit(state AuditEntry, cmd RecordReturnAudit) ([]any, error) {
	if strings.TrimSpace(cmd.EntryID) == "" ||
		strings.TrimSpace(cmd.LoanID) == "" ||
		strings.TrimSpace(cmd.PatronID) == "" ||
		strings.TrimSpace(cmd.CopyID) == "" ||
		cmd.ReturnedAt.IsZero() ||
		cmd.OverdueDays < 0 {
		return nil, ErrInvalidAuditPayload
	}
	if state.Version > 0 {
		return nil, nil
	}
	return []any{
		events.ReturnAuditRecorded{
			EntryID:     cmd.EntryID,
			LoanID:      cmd.LoanID,
			PatronID:    cmd.PatronID,
			CopyID:      cmd.CopyID,
			ReturnedAt:  cmd.ReturnedAt.UTC(),
			Damaged:     cmd.Damaged,
			OverdueDays: cmd.OverdueDays,
		},
	}, nil
}

type CopyReturnedNotice struct {
	EntryID     string
	LoanID      string
	PatronID    string
	CopyID      string
	ReturnedAt  time.Time
	Damaged     bool
	OverdueDays int64
	RecordedAt  time.Time
}

func ReturnAuditPolicy(notice CopyReturnedNotice) RecordReturnAudit {
	return RecordReturnAudit(notice)
}
