package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/loans/domain/events/v1"
)

// CheckoutCopy checks out an available copy to an eligible patron.
// PatronStatus, CopyStatus, and ActiveLoanCount are read inside the same write tx.
type CheckoutCopy struct {
	LoanID          string
	PatronID        string
	CopyID          string
	CheckedOutAt    time.Time
	PatronStatus    string
	CopyStatus      string
	ActiveLoanCount int
}

// ReturnCopy returns an active loan and computes overdue days.
type ReturnCopy struct {
	LoanID     string
	Damaged    bool
	ReturnedAt time.Time
}

// SyncPatronEligibility updates replicated patron eligibility state.
type SyncPatronEligibility struct {
	PatronID  string
	Status    string
	UpdatedAt time.Time
}

// SyncCopyAvailability updates replicated copy availability state.
type SyncCopyAvailability struct {
	CopyID    string
	Status    string
	UpdatedAt time.Time
}

// ComputeOverdueDays computes floor((returnedAt - dueAt) / 24h) when returnedAt > dueAt, else 0.
func ComputeOverdueDays(dueAt, returnedAt time.Time) int64 {
	if !returnedAt.After(dueAt) {
		return 0
	}
	return int64(returnedAt.Sub(dueAt) / (24 * time.Hour))
}

// DecideCheckoutCopy validates eligibility, availability, loan limit, and emits CopyCheckedOut.
func DecideCheckoutCopy(s Loan, cmd CheckoutCopy) ([]any, error) {
	if s.Status != LoanStatusUnknown {
		return nil, ErrCopyAlreadyCheckedOut
	}
	if strings.TrimSpace(cmd.LoanID) == "" || strings.TrimSpace(cmd.PatronID) == "" || strings.TrimSpace(cmd.CopyID) == "" || cmd.CheckedOutAt.IsZero() {
		return nil, ErrInvalidLoanDetails
	}
	if cmd.PatronStatus != "active" {
		return nil, ErrPatronNotEligible
	}
	if cmd.CopyStatus != "available" {
		return nil, ErrCopyNotAvailable
	}
	if cmd.ActiveLoanCount >= MaxActiveLoansPerPatron {
		return nil, ErrPatronLoanLimitExceeded
	}
	checkedOut := cmd.CheckedOutAt.UTC()
	return []any{eventsv1.CopyCheckedOut{
		LoanID:       strings.TrimSpace(cmd.LoanID),
		PatronID:     strings.TrimSpace(cmd.PatronID),
		CopyID:       strings.TrimSpace(cmd.CopyID),
		CheckedOutAt: checkedOut,
		DueAt:        checkedOut.Add(StandardLoanDuration),
	}}, nil
}

// DecideReturnCopy validates the active loan and emits CopyReturned with overdue_days and damaged.
func DecideReturnCopy(s Loan, cmd ReturnCopy) ([]any, error) {
	if s.Status == LoanStatusUnknown {
		return nil, ErrLoanNotFound
	}
	if s.Status == LoanStatusReturned {
		return nil, ErrLoanAlreadyReturned
	}
	if cmd.ReturnedAt.IsZero() || cmd.ReturnedAt.Before(s.CheckedOutAt) {
		return nil, ErrInvalidLoanDetails
	}
	returned := cmd.ReturnedAt.UTC()
	return []any{eventsv1.CopyReturned{
		LoanID:      s.ID,
		PatronID:    s.PatronID,
		CopyID:      s.CopyID,
		DueAt:       s.DueAt,
		ReturnedAt:  returned,
		OverdueDays: ComputeOverdueDays(s.DueAt, returned),
		Damaged:     cmd.Damaged,
	}}, nil
}

// DecideSyncPatronEligibility emits PatronEligibilitySynced when status changes or advances timestamp.
func DecideSyncPatronEligibility(s PatronEligibility, cmd SyncPatronEligibility) ([]any, error) {
	if strings.TrimSpace(cmd.PatronID) == "" || strings.TrimSpace(cmd.Status) == "" || cmd.UpdatedAt.IsZero() {
		return nil, ErrInvalidLoanDetails
	}
	// Never resurrect an erased patron.
	if s.Status == "erased" && cmd.Status != "erased" {
		return nil, nil
	}
	// Ignore stale out-of-order updates.
	if !s.UpdatedAt.IsZero() && cmd.UpdatedAt.Before(s.UpdatedAt) {
		return nil, nil
	}
	if s.Status == cmd.Status && s.UpdatedAt.Equal(cmd.UpdatedAt.UTC()) {
		return nil, nil
	}
	return []any{eventsv1.PatronEligibilitySynced{
		PatronID:  cmd.PatronID,
		Status:    cmd.Status,
		UpdatedAt: cmd.UpdatedAt.UTC(),
	}}, nil
}

// DecideSyncCopyAvailability emits CopyAvailabilitySynced when status changes or advances timestamp.
func DecideSyncCopyAvailability(s CopyAvailability, cmd SyncCopyAvailability) ([]any, error) {
	if strings.TrimSpace(cmd.CopyID) == "" || strings.TrimSpace(cmd.Status) == "" || cmd.UpdatedAt.IsZero() {
		return nil, ErrInvalidLoanDetails
	}
	// Never resurrect a retired copy.
	if s.Status == "retired" && cmd.Status != "retired" {
		return nil, nil
	}
	if !s.UpdatedAt.IsZero() && cmd.UpdatedAt.Before(s.UpdatedAt) {
		return nil, nil
	}
	if s.Status == cmd.Status && s.UpdatedAt.Equal(cmd.UpdatedAt.UTC()) {
		return nil, nil
	}
	return []any{eventsv1.CopyAvailabilitySynced{
		CopyID:    cmd.CopyID,
		Status:    cmd.Status,
		UpdatedAt: cmd.UpdatedAt.UTC(),
	}}, nil
}
