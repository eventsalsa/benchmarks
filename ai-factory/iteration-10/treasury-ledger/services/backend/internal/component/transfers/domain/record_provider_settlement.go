package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv2 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v2"
)

const DefaultSettlementRail = "WIRE"

type RecordProviderSettlement struct {
	TransferID        uuid.UUID
	ProviderReference string
	SettlementRail    string
	SettlementBatchID string
	SettledAt         time.Time
}

func DecideRecordProviderSettlement(state Transfer, cmd RecordProviderSettlement) ([]any, error) {
	if cmd.TransferID == uuid.Nil() || strings.TrimSpace(cmd.ProviderReference) == "" || cmd.SettledAt.IsZero() {
		return nil, ErrInvalidTransferInput
	}
	if state.Status == StatusNone {
		return nil, ErrTransferNotFound
	}
	if state.Status == StatusSettled {
		return nil, nil
	}
	if state.Status != StatusInitiated && state.Status != StatusSubmitted {
		return nil, ErrInvalidTransferState
	}

	settledAt := cmd.SettledAt.UTC()
	rail := strings.ToUpper(strings.TrimSpace(cmd.SettlementRail))
	if rail == "" {
		rail = DefaultSettlementRail
	}
	batchID := strings.TrimSpace(cmd.SettlementBatchID)
	if batchID == "" {
		batchID = "standard-" + settledAt.Format("2006-01-02")
	}

	return []any{
		eventsv2.TransferSettled{
			TransferID:           state.ID,
			CustomerID:           state.CustomerID,
			SourceAccountID:      state.SourceAccountID,
			DestinationAccountID: state.DestinationAccountID,
			AmountMinor:          state.AmountMinor,
			Currency:             state.Currency,
			ProviderReference:    strings.TrimSpace(cmd.ProviderReference),
			SettlementRail:       rail,
			SettlementBatchID:    batchID,
			SettledAt:            settledAt,
		},
	}, nil
}
