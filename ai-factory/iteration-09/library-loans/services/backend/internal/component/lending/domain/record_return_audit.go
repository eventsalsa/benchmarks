package domain

import (
	"time"

	eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"
)

type RecordReturnAudit struct {
	LoanID       string
	CopyID       string
	PatronID     string
	ReturnedAt   time.Time
	Condition    string
	OverdueDays  int64
	LateFeeCents int64
}

func DecideRecordReturnAudit(state ReturnAuditState, cmd RecordReturnAudit) ([]eventsv1.Event, error) {
	if state.Exists {
		if state.CopyID == cmd.CopyID &&
			state.PatronID == cmd.PatronID &&
			sameAuditTimestamp(state.ReturnedAt, cmd.ReturnedAt) &&
			state.Condition == cmd.Condition &&
			state.OverdueDays == cmd.OverdueDays &&
			state.LateFeeCents == cmd.LateFeeCents {
			return nil, nil
		}
		return nil, ErrReturnAuditConflict
	}
	return []eventsv1.Event{eventsv1.ReturnAuditRecorded{
		LoanID:       state.ID,
		CopyID:       cmd.CopyID,
		PatronID:     cmd.PatronID,
		ReturnedAt:   cmd.ReturnedAt,
		Condition:    cmd.Condition,
		OverdueDays:  cmd.OverdueDays,
		LateFeeCents: cmd.LateFeeCents,
	}}, nil
}

// sameAuditTimestamp compares audit facts at the microsecond precision persisted by PostgreSQL.
func sameAuditTimestamp(a, b time.Time) bool {
	return a.UTC().Truncate(time.Microsecond).Equal(b.UTC().Truncate(time.Microsecond))
}
