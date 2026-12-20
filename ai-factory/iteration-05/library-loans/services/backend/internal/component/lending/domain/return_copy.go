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

// DeskReturnCopy records a librarian returning an active loan on behalf of a patron.
type DeskReturnCopy struct {
	CopyID     string
	LoanID     string
	ReturnedBy string
	Condition  string
	ReturnedAt string
}

// DecideReturnCopy validates Rules 6, 7, 8, 9, and 10 for patron returns.
func DecideReturnCopy(state LoanCopy, cmd ReturnCopy) ([]Event, error) {
	return decideReturn(state, cmd.CopyID, cmd.LoanID, cmd.ReturnedBy, cmd.Condition, cmd.ReturnedAt, true)
}

// DecideDeskReturnCopy validates Rules 6, 7, 8, 9, and 10 for librarian desk returns.
func DecideDeskReturnCopy(state LoanCopy, cmd DeskReturnCopy) ([]Event, error) {
	return decideReturn(state, cmd.CopyID, cmd.LoanID, cmd.ReturnedBy, cmd.Condition, cmd.ReturnedAt, false)
}

func decideReturn(
	state LoanCopy,
	rawCopyID, rawLoanID, rawReturnedBy, rawCondition, rawReturnedAt string,
	enforceBorrower bool,
) ([]Event, error) {
	copyID := strings.TrimSpace(rawCopyID)
	loanID := strings.TrimSpace(rawLoanID)
	returnedBy := strings.TrimSpace(rawReturnedBy)
	condition := strings.TrimSpace(rawCondition)
	returnedAt := strings.TrimSpace(rawReturnedAt)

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
	if enforceBorrower && returnedBy != state.BorrowerID {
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
