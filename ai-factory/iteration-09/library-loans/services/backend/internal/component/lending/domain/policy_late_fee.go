package domain

import eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"

// LateFeePolicy maps an overdue LoanReturned to AssessLateFee.
func LateFeePolicy(ev eventsv1.LoanReturned) (AssessLateFee, bool) {
	if ev.OverdueDays <= 0 {
		return AssessLateFee{}, false
	}
	return AssessLateFee{
		LoanID:      ev.LoanID,
		PatronID:    ev.PatronID,
		AmountCents: ev.LateFeeCents,
		OverdueDays: ev.OverdueDays,
		AssessedAt:  ev.ReturnedAt,
	}, true
}
