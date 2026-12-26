package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// DecideInitiate validates and emits TransferInitiated for a new transfer.
func DecideInitiate(state Transfer, cmd InitiateTransfer) ([]any, error) {
	if state.Status != StatusNone {
		return nil, ErrAlreadyExists
	}
	if strings.TrimSpace(cmd.TransferID) == "" ||
		strings.TrimSpace(cmd.SourceAccountID) == "" ||
		strings.TrimSpace(cmd.DestinationAccountID) == "" ||
		cmd.SourceAccountID == cmd.DestinationAccountID ||
		cmd.AmountCents <= 0 ||
		!shared.IsValidCurrency(cmd.Currency) ||
		strings.TrimSpace(cmd.AccountNumber) == "" ||
		strings.TrimSpace(cmd.RoutingNumber) == "" ||
		strings.TrimSpace(cmd.ExternalReference) == "" {
		return nil, ErrInvalidTransfer
	}
	return []any{
		eventsv1.TransferInitiated{
			TransferID:           cmd.TransferID,
			SourceAccountID:      cmd.SourceAccountID,
			DestinationAccountID: cmd.DestinationAccountID,
			AmountCents:          cmd.AmountCents,
			Currency:             cmd.Currency,
			AccountNumber:        strings.TrimSpace(cmd.AccountNumber),
			RoutingNumber:        strings.TrimSpace(cmd.RoutingNumber),
			ExternalReference:    strings.TrimSpace(cmd.ExternalReference),
			InitiatedAt:          cmd.InitiatedAt.UTC(),
		},
	}, nil
}
