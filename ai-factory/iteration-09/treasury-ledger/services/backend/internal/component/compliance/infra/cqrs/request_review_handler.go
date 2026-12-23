package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"

	"example.com/treasury-ledger/internal/component/compliance/domain"
	commands "example.com/treasury-ledger/internal/component/compliance/public/commands/v1"
)

// RequestComplianceReviewHandler adapts the public compliance command to the domain handler.
type RequestComplianceReviewHandler struct {
	domain command.Handler[domain.RequestComplianceReview]
}

// Handle implements command.Handler.
func (h *RequestComplianceReviewHandler) Handle(ctx context.Context, cmd commands.RequestComplianceReview) error {
	err := h.domain.Handle(ctx, domain.RequestComplianceReview{
		TransferID:     cmd.TransferID,
		CustomerID:     cmd.CustomerID,
		AmountMinor:    cmd.AmountMinor,
		Currency:       cmd.Currency,
		ThresholdMinor: cmd.ThresholdMinor,
		SettledAt:      cmd.SettledAt,
		RequestedAt:    cmd.RequestedAt,
	})
	return MapError(err)
}
