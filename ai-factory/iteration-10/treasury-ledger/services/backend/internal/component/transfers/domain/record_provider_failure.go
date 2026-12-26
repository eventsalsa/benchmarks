package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

type RecordProviderFailure struct {
	TransferID uuid.UUID
	Reason     string
	FailedAt   time.Time
}

func DecideRecordProviderFailure(state Transfer, cmd RecordProviderFailure) ([]any, error) {
	if cmd.TransferID == uuid.Nil() || strings.TrimSpace(cmd.Reason) == "" || cmd.FailedAt.IsZero() {
		return nil, ErrInvalidTransferInput
	}
	if state.Status == StatusNone {
		return nil, ErrTransferNotFound
	}
	if state.Status == StatusFailed {
		return nil, nil
	}
	if state.Status != StatusInitiated && state.Status != StatusSubmitted {
		return nil, ErrInvalidTransferState
	}

	return []any{
		eventsv1.TransferFailed{
			TransferID: state.ID,
			CustomerID: state.CustomerID,
			Reason:     strings.TrimSpace(cmd.Reason),
			FailedAt:   cmd.FailedAt.UTC(),
		},
	}, nil
}
