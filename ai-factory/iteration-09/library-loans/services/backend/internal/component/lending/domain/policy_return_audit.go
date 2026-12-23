package domain

import eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"

// ReturnAuditPolicy always maps LoanReturned to RecordReturnAudit.
func ReturnAuditPolicy(ev eventsv1.LoanReturned) RecordReturnAudit {
	return RecordReturnAudit{
		LoanID:       ev.LoanID,
		CopyID:       ev.CopyID,
		PatronID:     ev.PatronID,
		ReturnedAt:   ev.ReturnedAt,
		Condition:    ev.Condition,
		OverdueDays:  ev.OverdueDays,
		LateFeeCents: ev.LateFeeCents,
	}
}
