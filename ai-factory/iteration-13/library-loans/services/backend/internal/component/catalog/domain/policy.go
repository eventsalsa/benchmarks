package domain

import (
	"strings"
	"time"
)

// LoanReturnedNotice is the ACL-translated notice from lending.integration.loan_returned.v1.
type LoanReturnedNotice struct {
	LoanID     string
	CopyID     string
	Condition  string
	Notes      string
	ReturnedAt time.Time
}

// CopyReturnPolicyDecision returns either a RestockCopy or QuarantineCopy command.
func DecideCopyReturnPolicy(n LoanReturnedNotice) (any, error) {
	switch strings.ToLower(strings.TrimSpace(n.Condition)) {
	case "intact":
		return RestockCopy{
			CopyID:      n.CopyID,
			LoanID:      n.LoanID,
			RestockedAt: n.ReturnedAt.UTC(),
		}, nil
	case "damaged":
		reason := strings.TrimSpace(n.Notes)
		if reason == "" {
			reason = DefaultDamageReason
		}
		return QuarantineCopy{
			CopyID:        n.CopyID,
			LoanID:        n.LoanID,
			Reason:        reason,
			QuarantinedAt: n.ReturnedAt.UTC(),
		}, nil
	default:
		return nil, ErrInvalidCopyInput
	}
}
