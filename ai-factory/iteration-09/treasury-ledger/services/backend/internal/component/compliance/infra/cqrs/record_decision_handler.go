package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"

	"example.com/treasury-ledger/internal/component/compliance/domain"
	commands "example.com/treasury-ledger/internal/component/compliance/public/commands/v1"
)

// RecordComplianceDecisionHandler adapts the public compliance command to the domain handler.
type RecordComplianceDecisionHandler struct {
	domain command.Handler[domain.RecordComplianceDecision]
}

// Handle implements command.Handler.
func (h *RecordComplianceDecisionHandler) Handle(ctx context.Context, cmd commands.RecordComplianceDecision) error {
	err := h.domain.Handle(ctx, domain.RecordComplianceDecision{
		TransferID: cmd.TransferID,
		Decision:   domain.Decision(cmd.Decision),
		Reason:     cmd.Reason,
		ReviewerID: cmd.ReviewerID,
		DecidedAt:  cmd.DecidedAt,
	})
	return MapError(err)
}
