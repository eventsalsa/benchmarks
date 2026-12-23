package domain

import eventsv1 "example.com/library-lending/backend/internal/component/lending/domain/events/v1"

// CheckoutCopyPolicy maps LoanCheckedOut to MarkCopyOnLoan.
func CheckoutCopyPolicy(ev eventsv1.LoanCheckedOut) MarkCopyOnLoan {
	return MarkCopyOnLoan{
		CopyID:   ev.CopyID,
		LoanID:   ev.LoanID,
		MarkedAt: ev.CheckedOutAt,
	}
}
