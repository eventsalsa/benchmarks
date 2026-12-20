package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// RestockCopy returns a pending-inspection copy to the available shelf.
type RestockCopy struct {
	CopyID      string
	LoanID      string
	RestockedAt string
}

// QuarantineDamagedCopy removes a pending-inspection damaged copy from circulation.
type QuarantineDamagedCopy struct {
	CopyID        string
	LoanID        string
	Reason        string
	QuarantinedAt string
}

// DecideRestockCopy validates Rule 12 of the lending domain specification.
func DecideRestockCopy(state LoanCopy, cmd RestockCopy) ([]Event, error) {
	copyID := strings.TrimSpace(cmd.CopyID)
	loanID := strings.TrimSpace(cmd.LoanID)
	restockedAt := strings.TrimSpace(cmd.RestockedAt)
	if copyID == "" || loanID == "" {
		return nil, ErrInvalidReturnCondition
	}
	if _, err := parseTimestamp(restockedAt); err != nil {
		return nil, ErrInvalidReturnCondition
	}
	if state.Status == "" {
		return nil, ErrCopyNotFound
	}
	if state.Status == StatusAvailable && state.LastReturnedLoanID == loanID {
		return nil, nil
	}
	if state.Status != StatusPendingInspection || state.LastReturnedLoanID != loanID {
		return nil, ErrCopyNotPendingDisposition
	}
	return []Event{
		eventsv1.CopyRestocked{
			CopyID:      copyID,
			LoanID:      loanID,
			RestockedAt: restockedAt,
		},
	}, nil
}

// DecideQuarantineDamagedCopy validates Rule 13 of the lending domain specification.
func DecideQuarantineDamagedCopy(state LoanCopy, cmd QuarantineDamagedCopy) ([]Event, error) {
	copyID := strings.TrimSpace(cmd.CopyID)
	loanID := strings.TrimSpace(cmd.LoanID)
	reason := strings.TrimSpace(cmd.Reason)
	quarantinedAt := strings.TrimSpace(cmd.QuarantinedAt)
	if copyID == "" || loanID == "" || reason == "" {
		return nil, ErrInvalidReturnCondition
	}
	if _, err := parseTimestamp(quarantinedAt); err != nil {
		return nil, ErrInvalidReturnCondition
	}
	if state.Status == "" {
		return nil, ErrCopyNotFound
	}
	if state.Status == StatusQuarantined && state.LastReturnedLoanID == loanID {
		return nil, nil
	}
	if state.Status != StatusPendingInspection || state.LastReturnedLoanID != loanID {
		return nil, ErrCopyNotPendingDisposition
	}
	return []Event{
		eventsv1.CopyQuarantined{
			CopyID:        copyID,
			LoanID:        loanID,
			Reason:        reason,
			QuarantinedAt: quarantinedAt,
		},
	}, nil
}
