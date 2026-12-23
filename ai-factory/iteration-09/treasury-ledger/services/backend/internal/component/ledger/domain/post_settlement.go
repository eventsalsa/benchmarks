package domain

import (
	"strings"
	"time"

	eventsv1 "example.com/treasury-ledger/internal/component/ledger/domain/events/v1"
)

// PostSettlement is the domain command that posts a settled transfer.
type PostSettlement struct {
	TransferID      string
	DebitAccountID  string
	CreditAccountID string
	AmountMinor     int64
	Currency        string
	SettledAt       time.Time
	PostedAt        time.Time
}

// DecidePostSettlement validates and decides a settlement posting.
func DecidePostSettlement(state JournalEntry, cmd PostSettlement) ([]any, error) {
	if state.Posted || state.Version > 0 {
		return nil, nil
	}
	transferID := strings.TrimSpace(cmd.TransferID)
	stateTransferID := strings.TrimSpace(state.TransferID)
	if transferID == "" || stateTransferID == "" || transferID != stateTransferID {
		return nil, ErrInvalidTransferID
	}
	if cmd.AmountMinor <= 0 {
		return nil, ErrInvalidAmount
	}
	if !validCurrency(cmd.Currency) {
		return nil, ErrInvalidCurrency
	}
	debit := strings.TrimSpace(cmd.DebitAccountID)
	credit := strings.TrimSpace(cmd.CreditAccountID)
	if debit == "" || credit == "" || debit == credit {
		return nil, ErrInvalidAccounts
	}
	return []any{eventsv1.SettlementPosted{
		TransferID:      transferID,
		DebitAccountID:  debit,
		CreditAccountID: credit,
		AmountMinor:     cmd.AmountMinor,
		Currency:        cmd.Currency,
		SettledAt:       cmd.SettledAt,
		PostedAt:        cmd.PostedAt,
	}}, nil
}
