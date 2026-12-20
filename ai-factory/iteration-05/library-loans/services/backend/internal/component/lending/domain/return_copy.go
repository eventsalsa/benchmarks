package domain

import (
	"strings"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// ReturnCopy records a patron returning an active loan at the desk or self-service path.
type ReturnCopy struct {
	CopyID     string
	LoanID     string
	ReturnedBy string
	Condition  string
	ReturnedAt string
}

// DecideReturnCopy validates Rules 6, 7, 8, 9, and 10 for patron returns.
func DecideReturnCopy(state LoanCopy, cmd ReturnCopy) ([]Event, error) {
	copyID := strings.TrimSpace(cmd.CopyID)
	loanID := strings.TrimSpace(cmd.LoanID)
	returnedBy := strings.TrimSpace(cmd.ReturnedBy)
	condition := strings.TrimSpace(cmd.Condition)
	returnedAt := strings.TrimSpace(cmd.ReturnedAt)

	if copyID == "" || loanID == "" || returnedBy == "" {
		return nil, ErrInvalidReturnCondition
	}
	if _, err := parseTimestamp(returnedAt); err != nil {
		return nil, ErrInvalidReturnCondition
	}
	if condition != "good" && condition != "damaged" {
		return nil, ErrInvalidReturnCondition
	}
	if state.Status == "" {
		return nil, ErrCopyNotFound
	}
	if state.LastReturnedLoanID != "" && state.LastReturnedLoanID == loanID {
		return nil, nil
	}
	if state.Status != StatusCheckedOut || state.ActiveLoanID != loanID {
		return nil, ErrLoanNotActive
	}
	if returnedBy != state.BorrowerID {
		return nil, ErrLoanNotActive
	}
	return []Event{
		eventsv1.LoanReturned{
			CopyID:     copyID,
			LoanID:     loanID,
			ReturnedBy: returnedBy,
			Condition:  condition,
			ReturnedAt: returnedAt,
		},
	}, nil
}
