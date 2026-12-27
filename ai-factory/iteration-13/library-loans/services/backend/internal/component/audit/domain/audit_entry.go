package domain

import (
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/audit/domain/events/v1"
)

// AuditEntry holds an immutable return audit record.
type AuditEntry struct {
	AuditID     string
	LoanID      string
	PatronID    string
	CopyID      string
	Condition   string
	OverdueDays int64
	ReturnedAt  time.Time
	DueAt       time.Time
	RecordedAt  time.Time
	Exists      bool
}

// RecordLoanReturnAudit internal policy command intent.
type RecordLoanReturnAudit struct {
	AuditID     string
	LoanID      string
	PatronID    string
	CopyID      string
	Condition   string
	OverdueDays int64
	ReturnedAt  time.Time
	DueAt       time.Time
	RecordedAt  time.Time
}

func InitialAuditEntry(id string) AuditEntry {
	return AuditEntry{AuditID: id}
}

func EvolveAuditEntry(s AuditEntry, ev any) AuditEntry {
	if e, ok := ev.(events.LoanReturnAudited); ok {
		s.AuditID = e.AuditID
		s.LoanID = e.LoanID
		s.PatronID = e.PatronID
		s.CopyID = e.CopyID
		s.Condition = e.Condition
		s.OverdueDays = e.OverdueDays
		s.ReturnedAt = e.ReturnedAt
		s.DueAt = e.DueAt
		s.RecordedAt = e.RecordedAt
		s.Exists = true
	}
	return s
}

func DecideRecordLoanReturnAudit(s AuditEntry, cmd RecordLoanReturnAudit) ([]any, error) {
	if s.Exists && s.LoanID == cmd.LoanID {
		return nil, nil
	}
	cond := strings.ToLower(strings.TrimSpace(cmd.Condition))
	if strings.TrimSpace(cmd.AuditID) == "" ||
		strings.TrimSpace(cmd.LoanID) == "" ||
		strings.TrimSpace(cmd.PatronID) == "" ||
		strings.TrimSpace(cmd.CopyID) == "" ||
		(cond != "intact" && cond != "damaged") ||
		cmd.OverdueDays < 0 ||
		cmd.ReturnedAt.IsZero() ||
		cmd.DueAt.IsZero() ||
		cmd.RecordedAt.IsZero() {
		return nil, ErrInvalidAuditInput
	}
	return []any{events.LoanReturnAudited{
		AuditID:     cmd.AuditID,
		LoanID:      cmd.LoanID,
		PatronID:    cmd.PatronID,
		CopyID:      cmd.CopyID,
		Condition:   cond,
		OverdueDays: cmd.OverdueDays,
		ReturnedAt:  cmd.ReturnedAt.UTC(),
		DueAt:       cmd.DueAt.UTC(),
		RecordedAt:  cmd.RecordedAt.UTC(),
	}}, nil
}

// EventName returns the canonical domain event name matching audit.choreo.
func EventName(ev any) string {
	if _, ok := ev.(events.LoanReturnAudited); ok {
		return "LoanReturnAudited"
	}
	return ""
}
