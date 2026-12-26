package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/shared"
)

type InitiateTransfer struct {
	TransferID               uuid.UUID
	CustomerID               uuid.UUID
	SourceAccountID          string
	DestinationAccountID     string
	AmountMinor              int64
	Currency                 string
	BeneficiaryName          string
	BeneficiaryAccountNumber string
	BeneficiaryRoutingNumber string
	IdempotencyKey           string
	InitiatedAt              time.Time
}

func DecideInitiateTransfer(state Transfer, cmd InitiateTransfer) ([]any, error) {
	if cmd.TransferID == uuid.Nil() || cmd.CustomerID == uuid.Nil() {
		return nil, ErrInvalidTransferInput
	}
	if cmd.AmountMinor <= 0 {
		return nil, ErrInvalidTransferInput
	}
	if !shared.IsSupportedCurrency(cmd.Currency) {
		return nil, ErrInvalidTransferInput
	}
	src := strings.TrimSpace(cmd.SourceAccountID)
	dst := strings.TrimSpace(cmd.DestinationAccountID)
	if src == "" || dst == "" || src == dst {
		return nil, ErrInvalidTransferInput
	}
	bName := strings.TrimSpace(cmd.BeneficiaryName)
	bAcct := strings.TrimSpace(cmd.BeneficiaryAccountNumber)
	bRoute := strings.TrimSpace(cmd.BeneficiaryRoutingNumber)
	idemKey := strings.TrimSpace(cmd.IdempotencyKey)
	if bName == "" || bAcct == "" || bRoute == "" || idemKey == "" {
		return nil, ErrInvalidTransferInput
	}
	if cmd.InitiatedAt.IsZero() {
		return nil, ErrInvalidTransferInput
	}

	if state.Status != StatusNone {
		if state.IdempotencyKey == idemKey {
			return nil, nil
		}
		return nil, ErrDuplicateIdempotencyKey
	}

	return []any{
		eventsv1.TransferInitiated{
			TransferID:               cmd.TransferID,
			CustomerID:               cmd.CustomerID,
			SourceAccountID:          src,
			DestinationAccountID:     dst,
			AmountMinor:              cmd.AmountMinor,
			Currency:                 cmd.Currency,
			BeneficiaryName:          bName,
			BeneficiaryAccountNumber: bAcct,
			BeneficiaryRoutingNumber: bRoute,
			IdempotencyKey:           idemKey,
			InitiatedAt:              cmd.InitiatedAt.UTC(),
		},
	}, nil
}
