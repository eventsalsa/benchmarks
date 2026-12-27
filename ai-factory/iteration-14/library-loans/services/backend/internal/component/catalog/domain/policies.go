package domain

import "time"

// CopyCheckedOutNotice is the translated local notice for loans.integration.copy_checked_out.v1.
type CopyCheckedOutNotice struct {
	CopyID     string
	LoanID     string
	OccurredAt time.Time
}

// CopyReturnedNotice is the translated local notice for loans.integration.copy_returned.v1.
type CopyReturnedNotice struct {
	CopyID     string
	LoanID     string
	Damaged    bool
	OccurredAt time.Time
}

// CheckoutStatusPolicy maps a checkout notice to MarkCopyCheckedOut.
func CheckoutStatusPolicy(n CopyCheckedOutNotice) MarkCopyCheckedOut {
	return MarkCopyCheckedOut{
		CopyID:     n.CopyID,
		LoanID:     n.LoanID,
		OccurredAt: n.OccurredAt.UTC(),
	}
}

// ReturnDispositionPolicy returns either RestockCopy (intact) or QuarantineCopy (damaged).
func ReturnDispositionPolicy(n CopyReturnedNotice) any {
	if n.Damaged {
		loanID := n.LoanID
		return QuarantineCopy{
			CopyID:     n.CopyID,
			LoanID:     &loanID,
			Reason:     "returned damaged",
			OccurredAt: n.OccurredAt.UTC(),
		}
	}
	return RestockCopy{
		CopyID:     n.CopyID,
		LoanID:     n.LoanID,
		OccurredAt: n.OccurredAt.UTC(),
	}
}
