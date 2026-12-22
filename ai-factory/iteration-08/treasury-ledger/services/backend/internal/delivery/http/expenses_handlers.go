package http

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/query"

	"treasury-ledger/backend/internal/component/expenses/public/commands"
	"treasury-ledger/backend/internal/component/expenses/public/queries"
	"treasury-ledger/backend/internal/delivery/http/gen"
)

// SubmitExpense handles POST /api/v1/expenses.
func (h *Handler) SubmitExpense(ctx context.Context, req *gen.SubmitExpenseRequest) (gen.SubmitExpenseRes, error) {
	if _, err := requireRole(ctx, RoleEmployee); err != nil {
		return nil, err
	}
	cmd := commands.SubmitExpense{
		ExpenseID:   req.ExpenseID,
		SubmitterID: req.SubmitterID,
		AmountCents: req.AmountCents,
		Description: req.Description,
		SubmittedAt: timestamp(h.now),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return h.expenseSummary(ctx, req.ExpenseID)
}

// AttachReceipt handles POST /api/v1/expenses/{expenseId}/receipts.
func (h *Handler) AttachReceipt(ctx context.Context, req *gen.AttachReceiptRequest, params gen.AttachReceiptParams) (gen.AttachReceiptRes, error) {
	if _, err := requireRole(ctx, RoleEmployee); err != nil {
		return nil, err
	}
	cmd := commands.AttachReceipt{
		ExpenseID:  params.ExpenseId,
		ReceiptID:  req.ReceiptID,
		StorageURI: req.StorageURI,
		AttachedAt: timestamp(h.now),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return h.expenseSummary(ctx, params.ExpenseId)
}

// ApproveExpense handles POST /api/v1/expenses/{expenseId}/approve.
func (h *Handler) ApproveExpense(ctx context.Context, req *gen.ApproveExpenseRequest, params gen.ApproveExpenseParams) (gen.ApproveExpenseRes, error) {
	if _, err := requireRole(ctx, RoleManager); err != nil {
		return nil, err
	}
	cmd := commands.ApproveExpense{
		ExpenseID:  params.ExpenseId,
		ApproverID: req.ApproverID,
		ApprovedAt: timestamp(h.now),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return h.expenseSummary(ctx, params.ExpenseId)
}

// RejectExpense handles POST /api/v1/expenses/{expenseId}/reject.
func (h *Handler) RejectExpense(ctx context.Context, req *gen.RejectExpenseRequest, params gen.RejectExpenseParams) (gen.RejectExpenseRes, error) {
	if _, err := requireRole(ctx, RoleManager); err != nil {
		return nil, err
	}
	cmd := commands.RejectExpense{
		ExpenseID:  params.ExpenseId,
		ApproverID: req.ApproverID,
		Reason:     req.Reason,
		RejectedAt: timestamp(h.now),
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return h.expenseSummary(ctx, params.ExpenseId)
}

// GetExpenseSummary handles GET /api/v1/expenses/{expenseId}.
func (h *Handler) GetExpenseSummary(ctx context.Context, params gen.GetExpenseSummaryParams) (gen.GetExpenseSummaryRes, error) {
	if _, err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	return h.expenseSummary(ctx, params.ExpenseId)
}

// ListExpenseSummaries handles GET /api/v1/expenses.
func (h *Handler) ListExpenseSummaries(ctx context.Context) (gen.ListExpenseSummariesRes, error) {
	if _, err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	summaries, err := query.Execute[[]queries.ExpenseSummary](ctx, h.queryBus, queries.ListExpenseSummaries{})
	if err != nil {
		return nil, err
	}
	result := make(gen.ListExpenseSummariesOKApplicationJSON, 0, len(summaries))
	for _, summary := range summaries {
		result = append(result, *toGenExpenseSummary(summary))
	}
	return &result, nil
}

func (h *Handler) expenseSummary(ctx context.Context, expenseID string) (*gen.ExpenseSummary, error) {
	summary, err := query.Execute[queries.ExpenseSummary](ctx, h.queryBus, queries.GetExpenseSummary{ExpenseID: expenseID})
	if err != nil {
		return nil, err
	}
	return toGenExpenseSummary(summary), nil
}

func toGenExpenseSummary(summary queries.ExpenseSummary) *gen.ExpenseSummary {
	receipts := summary.ReceiptIDs
	if receipts == nil {
		receipts = []string{}
	}
	return &gen.ExpenseSummary{
		ExpenseID:   summary.ExpenseID,
		SubmitterID: summary.SubmitterID,
		AmountCents: summary.AmountCents,
		Description: summary.Description,
		Status:      summary.Status,
		ApproverID:  summary.ApproverID,
		Reason:      summary.Reason,
		ReceiptIds:  receipts,
	}
}

func timestamp(now func() time.Time) string {
	return now().UTC().Format(time.RFC3339)
}
