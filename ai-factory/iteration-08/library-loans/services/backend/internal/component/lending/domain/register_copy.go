package domain

import (
	"strings"

	v1 "example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// RegisterCopy is the domain command to register a library copy.
type RegisterCopy struct {
	CopyID            string
	ISBN              string
	Title             string
	DailyLateFeeCents int64
	MaxLoanDays       int64
}

// DecideRegisterCopy validates and decides events for RegisterCopy.
func DecideRegisterCopy(state Copy, cmd RegisterCopy) ([]CopyEvent, error) {
	if strings.TrimSpace(cmd.ISBN) == "" {
		return nil, ErrInvalidISBN
	}
	if strings.TrimSpace(cmd.Title) == "" {
		return nil, ErrInvalidTitle
	}
	if cmd.DailyLateFeeCents < 0 {
		return nil, ErrNegativeDailyLateFee
	}
	if cmd.MaxLoanDays <= 0 {
		return nil, ErrInvalidMaxLoanDays
	}
	if state.Exists() {
		identical := state.ISBN == cmd.ISBN &&
			state.Title == cmd.Title &&
			state.DailyLateFeeCents == cmd.DailyLateFeeCents &&
			state.MaxLoanDays == cmd.MaxLoanDays
		if identical {
			return nil, nil
		}
		return nil, ErrCopyAlreadyExists
	}
	return []CopyEvent{v1.CopyRegistered{
		CopyID:            cmd.CopyID,
		ISBN:              cmd.ISBN,
		Title:             cmd.Title,
		DailyLateFeeCents: cmd.DailyLateFeeCents,
		MaxLoanDays:       cmd.MaxLoanDays,
	}}, nil
}
