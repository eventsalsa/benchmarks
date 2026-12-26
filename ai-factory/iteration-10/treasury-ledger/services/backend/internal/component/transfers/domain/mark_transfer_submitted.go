package domain

import (
	"strings"
	"time"
	"uuid"

	eventsv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/transfers/domain/events/v1"
)

type MarkTransferSubmitted struct {
	TransferID        uuid.UUID
	ProviderReference string
	SubmittedAt       time.Time
}

func DecideMarkTransferSubmitted(state Transfer, cmd MarkTransferSubmitted) ([]any, error) {
	if cmd.TransferID == uuid.Nil() || strings.TrimSpace(cmd.ProviderReference) == "" || cmd.SubmittedAt.IsZero() {
		return nil, ErrInvalidTransferInput
	}
	if state.Status == StatusNone {
		return nil, ErrTransferNotFound
	}
	ref := strings.TrimSpace(cmd.ProviderReference)
	if state.Status == StatusSubmitted && state.ProviderReference == ref {
		return nil, nil
	}
	if state.Status != StatusInitiated {
		return nil, ErrInvalidTransferState
	}

	return []any{
		eventsv1.TransferSubmitted{
			TransferID:        state.ID,
			ProviderReference: ref,
			SubmittedAt:       cmd.SubmittedAt.UTC(),
		},
	}, nil
}
