package domain

import (
	"strings"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// DecideInitiateTransfer validates initiation invariants and emits TransferInitiated.
func DecideInitiateTransfer(state Transfer, cmd InitiateTransfer) ([]any, error) {
	if state.Status != "" {
		return nil, ErrDuplicateIdempotencyKey
	}

	transferID := strings.TrimSpace(cmd.TransferID)
	srcID := strings.TrimSpace(cmd.SourceAccountID)
	dstID := strings.TrimSpace(cmd.DestinationAccountID)
	acctNum := strings.TrimSpace(cmd.DestinationAccountNumber)
	routingNum := strings.TrimSpace(cmd.DestinationRoutingNumber)
	currency := strings.TrimSpace(cmd.Currency)
	idempotencyKey := strings.TrimSpace(cmd.IdempotencyKey)
	initiatedBy := strings.TrimSpace(cmd.InitiatedBy)

	if !shared.IsValidUUID(transferID) ||
		!shared.IsValidUUID(srcID) ||
		!shared.IsValidUUID(dstID) ||
		srcID == dstID ||
		cmd.AmountMinor <= 0 ||
		!shared.IsValidCurrency(currency) ||
		acctNum == "" ||
		routingNum == "" ||
		idempotencyKey == "" ||
		initiatedBy == "" ||
		cmd.InitiatedAt.IsZero() {
		return nil, ErrInvalidTransferRequest
	}

	return []any{
		eventsv1.TransferInitiated{
			TransferID:               transferID,
			SourceAccountID:          srcID,
			DestinationAccountID:     dstID,
			DestinationAccountNumber: acctNum,
			DestinationRoutingNumber: routingNum,
			DestinationAccountLast4:  shared.NormalizeLast4(acctNum),
			AmountMinor:              cmd.AmountMinor,
			Currency:                 currency,
			IdempotencyKey:           idempotencyKey,
			InitiatedBy:              initiatedBy,
			InitiatedAt:              cmd.InitiatedAt.UTC(),
		},
	}, nil
}
