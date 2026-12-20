package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

const maxLoanWindow = 30 * 24 * time.Hour

// CheckoutCopy starts an active loan for an available physical copy.
type CheckoutCopy struct {
	CopyID       string
	LoanID       string
	PatronID     string
	CheckedOutAt string
	DueAt        string
}

// DecideCheckoutCopy validates Rules 3, 4, and 5 of the lending domain specification.
func DecideCheckoutCopy(state LoanCopy, cmd CheckoutCopy) ([]Event, error) {
	copyID := strings.TrimSpace(cmd.CopyID)
	loanID := strings.TrimSpace(cmd.LoanID)
	patronID := strings.TrimSpace(cmd.PatronID)
	checkedOutAtRaw := strings.TrimSpace(cmd.CheckedOutAt)
	dueAtRaw := strings.TrimSpace(cmd.DueAt)

	if copyID == "" || loanID == "" || patronID == "" {
		return nil, ErrInvalidLoanRequest
	}
	checkedOutAt, err := parseTimestamp(checkedOutAtRaw)
	if err != nil {
		return nil, ErrInvalidLoanRequest
	}
	dueAt, err := parseTimestamp(dueAtRaw)
	if err != nil {
		return nil, ErrInvalidLoanRequest
	}
	loanWindow := dueAt.Sub(checkedOutAt)
	if loanWindow <= 0 || loanWindow > maxLoanWindow {
		return nil, ErrInvalidLoanRequest
	}
	if state.Status == "" {
		return nil, ErrCopyNotFound
	}
	if state.Status != StatusAvailable {
		return nil, ErrCopyNotAvailable
	}
	return []Event{
		eventsv1.LoanCheckedOut{
			CopyID:       copyID,
			LoanID:       loanID,
			PatronID:     patronID,
			CheckedOutAt: checkedOutAtRaw,
			DueAt:        dueAtRaw,
		},
	}, nil
}
