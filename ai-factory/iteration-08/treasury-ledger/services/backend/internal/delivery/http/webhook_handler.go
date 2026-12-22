package http

import (
	"context"

	"treasury-ledger/backend/internal/component/payouts/public/commands"
	"treasury-ledger/backend/internal/delivery/http/gen"
)

// RecordBankWebhook handles POST /api/v1/webhooks/bank after raw-body HMAC verification.
func (h *Handler) RecordBankWebhook(ctx context.Context, req *gen.BankWebhookRequest, _ gen.RecordBankWebhookParams) (gen.RecordBankWebhookRes, error) {
	occurredAt := req.OccurredAt
	if occurredAt == "" {
		occurredAt = timestamp(h.now)
	}
	cmd := commands.RecordBankWebhook{
		PayoutID:    req.PayoutID,
		ExternalRef: req.ExternalRef,
		Status:      req.Status,
		FailureCode: req.FailureCode,
		Reason:      req.Reason,
		OccurredAt:  occurredAt,
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return &gen.BankWebhookAccepted{
		PayoutID: req.PayoutID,
		Status:   "accepted",
	}, nil
}
