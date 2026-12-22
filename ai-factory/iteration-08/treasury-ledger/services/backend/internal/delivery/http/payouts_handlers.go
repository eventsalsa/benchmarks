package http

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/component/payouts/public/commands"
	"treasury-ledger/backend/internal/component/payouts/public/queries"
	"treasury-ledger/backend/internal/delivery/http/gen"
)

// GetPayoutLedgerEntry handles GET /api/v1/payouts/{payoutId}.
func (h *Handler) GetPayoutLedgerEntry(ctx context.Context, params gen.GetPayoutLedgerEntryParams) (gen.GetPayoutLedgerEntryRes, error) {
	if _, err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	entry, err := query.Execute[queries.PayoutLedgerEntry](ctx, h.queryBus, queries.GetPayoutLedgerEntry{PayoutID: params.PayoutId})
	if err != nil {
		return nil, err
	}
	return toGenPayoutLedgerEntry(entry), nil
}

// ListPayoutLedgerEntries handles GET /api/v1/payouts.
func (h *Handler) ListPayoutLedgerEntries(ctx context.Context) (gen.ListPayoutLedgerEntriesRes, error) {
	if _, err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	entries, err := query.Execute[[]queries.PayoutLedgerEntry](ctx, h.queryBus, queries.ListPayoutLedgerEntries{})
	if err != nil {
		return nil, err
	}
	result := make(gen.ListPayoutLedgerEntriesOKApplicationJSON, 0, len(entries))
	for _, entry := range entries {
		result = append(result, *toGenPayoutLedgerEntry(entry))
	}
	return &result, nil
}

// RetryPayout handles POST /api/v1/payouts/{payoutId}/retry.
func (h *Handler) RetryPayout(ctx context.Context, req gen.OptRetryPayoutRequest, params gen.RetryPayoutParams) (gen.RetryPayoutRes, error) {
	principal, err := requireRole(ctx, RoleFinanceOps)
	if err != nil {
		return nil, err
	}
	requestedBy := principal.ID
	if request, ok := req.Get(); ok {
		if value, set := request.RequestedBy.Get(); set && value != "" {
			requestedBy = value
		}
	}
	retriedAt := timestamp(h.now)
	cmd := commands.RetryPayout{
		PayoutID:    params.PayoutId,
		RequestedBy: requestedBy,
		RetriedAt:   retriedAt,
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return &gen.RetryPayoutResponse{
		PayoutID:    params.PayoutId,
		Status:      "retrying",
		RequestedBy: requestedBy,
		RetriedAt:   retriedAt,
	}, nil
}

func toGenPayoutLedgerEntry(entry queries.PayoutLedgerEntry) *gen.PayoutLedgerEntry {
	return &gen.PayoutLedgerEntry{
		PayoutID:       entry.PayoutID,
		ExpenseID:      entry.ExpenseID,
		RecipientID:    entry.RecipientID,
		AmountCents:    entry.AmountCents,
		Status:         entry.Status,
		AuditID:        entry.AuditID,
		IdempotencyKey: entry.IdempotencyKey,
		ExternalRef:    entry.ExternalRef,
		FailureCode:    entry.FailureCode,
		Reason:         entry.Reason,
		RetryCount:     entry.RetryCount,
		UpdatedAt:      entry.UpdatedAt,
	}
}
