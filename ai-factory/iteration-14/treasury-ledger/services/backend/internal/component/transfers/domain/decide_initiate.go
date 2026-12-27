package domain

import (
	"strings"

	eventsv2 "github.com/example/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
)

// DecideInitiateTransfer validates initiation invariants and emits TransferInitiated v2.
// When cmd.AmountMinor > approvalThresholdMinor, RequiresApproval is set to true and the
// transfer enters pending_approval without dispatching to PaymentProvider.
func DecideInitiateTransfer(state Transfer, cmd InitiateTransfer, approvalThresholdMinor int64) ([]any, error) {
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

	if approvalThresholdMinor < 0 ||
		!shared.IsValidUUID(transferID) ||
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

	requiresApproval := cmd.AmountMinor > approvalThresholdMinor

	return []any{
		eventsv2.TransferInitiated{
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
			RequiresApproval:         requiresApproval,
			InitiatedAt:              cmd.InitiatedAt.UTC(),
		},
	}, nil
}
