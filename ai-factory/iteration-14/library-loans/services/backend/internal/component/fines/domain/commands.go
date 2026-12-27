package domain

import (
	"strings"
	"time"

	eventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
)

// AssessLateFee assesses a late fee for an overdue returned loan.
type AssessLateFee struct {
	FineID      string
	LoanID      string
	PatronID    string
	CopyID      string
	OverdueDays int64
	AmountCents int64
	Currency    string
	AssessedAt  time.Time
}

// PayFine marks an open fine as paid.
type PayFine struct {
	FineID string
	PaidAt time.Time
}

// WaiveFine waives an open fine with a required reason.
type WaiveFine struct {
	FineID   string
	Reason   string
	WaivedAt time.Time
}

// CopyReturnedNotice is the translated local notice for loans.integration.copy_returned.v1.
type CopyReturnedNotice struct {
	FineID      string
	LoanID      string
	PatronID    string
	CopyID      string
	OverdueDays int64
	ReturnedAt  time.Time
}

// LateFeePolicy returns an AssessLateFee command when overdue_days > 0, or nil otherwise.
func LateFeePolicy(n CopyReturnedNotice) *AssessLateFee {
	if n.OverdueDays <= 0 {
		return nil
	}
	return &AssessLateFee{
		FineID:      n.FineID,
		LoanID:      n.LoanID,
		PatronID:    n.PatronID,
		CopyID:      n.CopyID,
		OverdueDays: n.OverdueDays,
		AmountCents: n.OverdueDays * LateFeeCentsPerDay,
		Currency:    CurrencyUSD,
		AssessedAt:  n.ReturnedAt.UTC(),
	}
}

// DecideAssessLateFee validates and emits LateFeeAssessed (idempotent if already assessed).
func DecideAssessLateFee(s Fine, cmd AssessLateFee) ([]any, error) {
	if cmd.OverdueDays <= 0 || cmd.AmountCents <= 0 {
		return nil, ErrInvalidLateFee
	}
	if strings.TrimSpace(cmd.FineID) == "" || strings.TrimSpace(cmd.LoanID) == "" || strings.TrimSpace(cmd.PatronID) == "" || strings.TrimSpace(cmd.CopyID) == "" || cmd.AssessedAt.IsZero() {
		return nil, ErrInvalidLateFee
	}
	if s.Status != StatusUnknown {
		return nil, nil // idempotent duplicate delivery
	}
	currency := strings.TrimSpace(cmd.Currency)
	if currency != CurrencyUSD {
		return nil, ErrInvalidLateFee
	}
	return []any{eventsv1.LateFeeAssessed{
		FineID:      cmd.FineID,
		LoanID:      cmd.LoanID,
		PatronID:    cmd.PatronID,
		CopyID:      cmd.CopyID,
		OverdueDays: cmd.OverdueDays,
		AmountCents: cmd.AmountCents,
		Currency:    currency,
		AssessedAt:  cmd.AssessedAt.UTC(),
	}}, nil
}

// DecidePayFine validates and emits FinePaid.
func DecidePayFine(s Fine, cmd PayFine) ([]any, error) {
	if s.Status == StatusUnknown {
		return nil, ErrFineNotFound
	}
	if s.Status != StatusOpen {
		return nil, ErrFineNotOpen
	}
	if cmd.PaidAt.IsZero() {
		return nil, ErrInvalidLateFee
	}
	return []any{eventsv1.FinePaid{
		FineID:   s.ID,
		PatronID: s.PatronID,
		PaidAt:   cmd.PaidAt.UTC(),
	}}, nil
}

// DecideWaiveFine validates and emits FineWaived.
func DecideWaiveFine(s Fine, cmd WaiveFine) ([]any, error) {
	if s.Status == StatusUnknown {
		return nil, ErrFineNotFound
	}
	if s.Status != StatusOpen {
		return nil, ErrFineNotOpen
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" || cmd.WaivedAt.IsZero() {
		return nil, ErrInvalidLateFee
	}
	return []any{eventsv1.FineWaived{
		FineID:   s.ID,
		PatronID: s.PatronID,
		Reason:   reason,
		WaivedAt: cmd.WaivedAt.UTC(),
	}}, nil
}
