package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/audit/domain/events/v1"
)

const (
	// ActionCopyCheckedOut identifies checkout audit entries.
	ActionCopyCheckedOut = "copy_checked_out"
	// ActionCopyReturned identifies return audit entries.
	ActionCopyReturned = "copy_returned"
)

// AuditRecord is the pure immutable state of an AuditRecord aggregate.
type AuditRecord struct {
	ID          string
	Action      string
	LoanID      string
	PatronID    string
	CopyID      string
	Damaged     bool
	OverdueDays int64
	OccurredAt  time.Time
}

// RecordAuditEntry records a single immutable audit record.
type RecordAuditEntry struct {
	RecordID    string
	Action      string
	LoanID      string
	PatronID    string
	CopyID      string
	Damaged     bool
	OverdueDays int64
	OccurredAt  time.Time
}

// InitialAuditRecord returns an empty AuditRecord state.
func InitialAuditRecord(id string) AuditRecord {
	return AuditRecord{ID: id}
}

// EvolveAuditRecord applies AuditEntryRecorded to state.
func EvolveAuditRecord(s AuditRecord, ev any) AuditRecord {
	if e, ok := ev.(eventsv1.AuditEntryRecorded); ok {
		s.ID = e.RecordID
		s.Action = e.Action
		s.LoanID = e.LoanID
		s.PatronID = e.PatronID
		s.CopyID = e.CopyID
		s.Damaged = e.Damaged
		s.OverdueDays = e.OverdueDays
		s.OccurredAt = e.OccurredAt.UTC()
	}
	return s
}

// DecideRecordAuditEntry validates and emits AuditEntryRecorded (idempotent if already recorded).
func DecideRecordAuditEntry(s AuditRecord, cmd RecordAuditEntry) ([]any, error) {
	action := strings.TrimSpace(cmd.Action)
	if action != ActionCopyCheckedOut && action != ActionCopyReturned {
		return nil, ErrInvalidAuditEntry
	}
	if strings.TrimSpace(cmd.RecordID) == "" ||
		strings.TrimSpace(cmd.LoanID) == "" ||
		strings.TrimSpace(cmd.PatronID) == "" ||
		strings.TrimSpace(cmd.CopyID) == "" ||
		cmd.OccurredAt.IsZero() {
		return nil, ErrInvalidAuditEntry
	}
	if s.Action != "" {
		return nil, nil // immutable & idempotent
	}
	return []any{eventsv1.AuditEntryRecorded{
		RecordID:    cmd.RecordID,
		Action:      action,
		LoanID:      cmd.LoanID,
		PatronID:    cmd.PatronID,
		CopyID:      cmd.CopyID,
		Damaged:     cmd.Damaged,
		OverdueDays: cmd.OverdueDays,
		OccurredAt:  cmd.OccurredAt.UTC(),
	}}, nil
}
