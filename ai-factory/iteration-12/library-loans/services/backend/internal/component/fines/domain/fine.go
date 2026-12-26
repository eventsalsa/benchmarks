package domain

import (
	"strings"
	"time"

	events "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
)

type FineStatus string

const (
	FineStatusOutstanding FineStatus = "outstanding"
	FineStatusPaid        FineStatus = "paid"

	DailyRateCents int64 = 100
)

type Fine struct {
	ID          string
	LoanID      string
	PatronID    string
	OverdueDays int64
	AmountCents int64
	Status      FineStatus
	AssessedAt  time.Time
	PaidAt      time.Time
	Version     int64
}

func InitialFine(id string) Fine {
	return Fine{ID: id}
}

func EvolveFine(state Fine, event any) Fine {
	switch ev := event.(type) {
	case events.LateFeeAssessed:
		state.ID = ev.FineID
		state.LoanID = ev.LoanID
		state.PatronID = ev.PatronID
		state.OverdueDays = ev.OverdueDays
		state.AmountCents = ev.AmountCents
		state.Status = FineStatusOutstanding
		state.Version++
	case events.FinePaid:
		state.Status = FineStatusPaid
		state.Version++
	}
	return state
}

type AssessLateFee struct {
	FineID      string
	LoanID      string
	PatronID    string
	OverdueDays int64
	AssessedAt  time.Time
}

func DecideAssessLateFee(state Fine, cmd AssessLateFee) ([]any, error) {
	if strings.TrimSpace(cmd.FineID) == "" || strings.TrimSpace(cmd.LoanID) == "" || strings.TrimSpace(cmd.PatronID) == "" || cmd.OverdueDays <= 0 {
		return nil, ErrInvalidOverdueDays
	}
	if state.Version > 0 {
		return nil, nil
	}
	return []any{
		events.LateFeeAssessed{
			FineID:      cmd.FineID,
			LoanID:      cmd.LoanID,
			PatronID:    cmd.PatronID,
			OverdueDays: cmd.OverdueDays,
			AmountCents: cmd.OverdueDays * DailyRateCents,
		},
	}, nil
}

type PayFine struct {
	FineID string
	PaidAt time.Time
}

func DecidePayFine(state Fine, cmd PayFine) ([]any, error) {
	if state.Version == 0 {
		return nil, ErrFineNotFound
	}
	if state.Status == FineStatusPaid {
		return nil, ErrFineAlreadyPaid
	}
	return []any{
		events.FinePaid{
			FineID: state.ID,
		},
	}, nil
}

type CopyReturnedNotice struct {
	FineID      string
	LoanID      string
	PatronID    string
	OverdueDays int64
	AssessedAt  time.Time
}

func LateFeePolicy(notice CopyReturnedNotice) (AssessLateFee, bool) {
	if notice.OverdueDays <= 0 {
		return AssessLateFee{}, false
	}
	return AssessLateFee(notice), true
}
