package domain

import (
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/billing/domain/events/v1"
)

// Fine pricing and status constants.
const (
	LateFeeCentsPerDay int64 = 150
	CurrencyUSD              = "USD"

	StatusUnpaid = "unpaid"
	StatusPaid   = "paid"
	StatusWaived = "waived"
)

// Fine holds late-fee aggregate state.
type Fine struct {
	FineID       string
	LoanID       string
	PatronID     string
	CopyID       string
	OverdueDays  int64
	AmountCents  int64
	Currency     string
	Status       string
	WaiverReason string
	AssessedAt   time.Time
	SettledAt    *time.Time
	Exists       bool
}

// AssessLateFee internal policy command intent.
type AssessLateFee struct {
	FineID      string
	LoanID      string
	PatronID    string
	CopyID      string
	OverdueDays int64
	AssessedAt  time.Time
}

// PayFine command intent.
type PayFine struct {
	FineID string
	PaidAt time.Time
}

// WaiveFine command intent.
type WaiveFine struct {
	FineID   string
	Reason   string
	WaivedAt time.Time
}

func InitialFine(id string) Fine {
	return Fine{FineID: id}
}

func EvolveFine(s Fine, ev any) Fine {
	switch e := ev.(type) {
	case events.LateFeeAssessed:
		s.FineID = e.FineID
		s.LoanID = e.LoanID
		s.PatronID = e.PatronID
		s.CopyID = e.CopyID
		s.OverdueDays = e.OverdueDays
		s.AmountCents = e.AmountCents
		s.Currency = e.Currency
		s.Status = StatusUnpaid
		s.WaiverReason = ""
		s.AssessedAt = e.AssessedAt
		s.SettledAt = nil
		s.Exists = true
	case events.FinePaid:
		s.Status = StatusPaid
		t := e.PaidAt
		s.SettledAt = &t
	case events.FineWaived:
		s.Status = StatusWaived
		s.WaiverReason = e.Reason
		t := e.WaivedAt
		s.SettledAt = &t
	}
	return s
}

func DecideAssessLateFee(s Fine, cmd AssessLateFee) ([]any, error) {
	if s.Exists && s.LoanID == cmd.LoanID {
		return nil, nil
	}
	if strings.TrimSpace(cmd.FineID) == "" ||
		strings.TrimSpace(cmd.LoanID) == "" ||
		strings.TrimSpace(cmd.PatronID) == "" ||
		strings.TrimSpace(cmd.CopyID) == "" ||
		cmd.OverdueDays <= 0 ||
		cmd.AssessedAt.IsZero() {
		return nil, ErrInvalidFineInput
	}
	return []any{events.LateFeeAssessed{
		FineID:      cmd.FineID,
		LoanID:      cmd.LoanID,
		PatronID:    cmd.PatronID,
		CopyID:      cmd.CopyID,
		OverdueDays: cmd.OverdueDays,
		AmountCents: cmd.OverdueDays * LateFeeCentsPerDay,
		Currency:    CurrencyUSD,
		AssessedAt:  cmd.AssessedAt.UTC(),
	}}, nil
}

func DecidePayFine(s Fine, cmd PayFine) ([]any, error) {
	if !s.Exists {
		return nil, ErrFineNotFound
	}
	if s.Status != StatusUnpaid {
		return nil, ErrFineNotUnpaid
	}
	if cmd.PaidAt.IsZero() {
		return nil, ErrInvalidFineInput
	}
	return []any{events.FinePaid{
		FineID: s.FineID,
		PaidAt: cmd.PaidAt.UTC(),
	}}, nil
}

func DecideWaiveFine(s Fine, cmd WaiveFine) ([]any, error) {
	if !s.Exists {
		return nil, ErrFineNotFound
	}
	if s.Status != StatusUnpaid {
		return nil, ErrFineNotUnpaid
	}
	reason := strings.TrimSpace(cmd.Reason)
	if reason == "" {
		return nil, ErrInvalidWaiverReason
	}
	if cmd.WaivedAt.IsZero() {
		return nil, ErrInvalidFineInput
	}
	return []any{events.FineWaived{
		FineID:   s.FineID,
		Reason:   reason,
		WaivedAt: cmd.WaivedAt.UTC(),
	}}, nil
}

// EventName returns the canonical domain event name matching billing.choreo.
func EventName(ev any) string {
	switch ev.(type) {
	case events.LateFeeAssessed:
		return "LateFeeAssessed"
	case events.FinePaid:
		return "FinePaid"
	case events.FineWaived:
		return "FineWaived"
	default:
		return ""
	}
}
