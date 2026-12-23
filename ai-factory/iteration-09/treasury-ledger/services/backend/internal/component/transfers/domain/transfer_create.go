package domain

import (
	"strings"

	eventsv1 "example.com/treasury-ledger/internal/component/transfers/domain/events/v1"
)

// DecideCreateTransfer validates and applies a transfer creation intent.
func DecideCreateTransfer(state Transfer, cmd CreateTransfer) ([]any, error) {
	if state.Status != "" || state.Version > 0 {
		return nil, ErrTransferAlreadyExists
	}
	if cmd.AmountMinor <= 0 {
		return nil, ErrInvalidAmount
	}
	if !validCurrency(cmd.Currency) {
		return nil, ErrInvalidCurrency
	}
	if !validBankingDetails(
		cmd.SourceAccountHolder,
		cmd.SourceAccountNumber,
		cmd.SourceBankCode,
		cmd.DestinationAccountHolder,
		cmd.DestinationAccountNumber,
		cmd.DestinationBankCode,
	) {
		return nil, ErrInvalidAccountDetails
	}
	return []any{eventsv1.TransferCreated{
		TransferID:               cmd.TransferID,
		CustomerID:               cmd.CustomerID,
		AmountMinor:              cmd.AmountMinor,
		Currency:                 cmd.Currency,
		SourceAccountHolder:      strings.TrimSpace(cmd.SourceAccountHolder),
		SourceAccountNumber:      strings.TrimSpace(cmd.SourceAccountNumber),
		SourceBankCode:           strings.TrimSpace(cmd.SourceBankCode),
		DestinationAccountHolder: strings.TrimSpace(cmd.DestinationAccountHolder),
		DestinationAccountNumber: strings.TrimSpace(cmd.DestinationAccountNumber),
		DestinationBankCode:      strings.TrimSpace(cmd.DestinationBankCode),
		CreatedAt:                cmd.CreatedAt,
	}}, nil
}
