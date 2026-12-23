package lendinghttp

import (
	"context"

	"eventsalsa.dev/cqrs/query"
	publiccommands "example.com/library-lending/backend/internal/component/lending/public/commands/v1"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
	"example.com/library-lending/backend/internal/delivery/http/lending/ogen"
)

func (h *Handler) CheckOutLoan(ctx context.Context, req *ogen.LoanCreateRequest) (*ogen.Loan, error) {
	loanID, err := optionalUUID(req.LoanID)
	if err != nil {
		return nil, err
	}
	copyID, err := canonicalUUID(req.CopyID)
	if err != nil {
		return nil, err
	}
	patronID, err := canonicalUUID(req.PatronID)
	if err != nil {
		return nil, err
	}
	cmd := publiccommands.CheckOutLoan{
		LoanID:       loanID,
		CopyID:       copyID,
		PatronID:     patronID,
		CheckedOutAt: timestampOrNow(req.CheckedOutAt),
		DueAt:        req.DueAt.UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return h.loadLoan(ctx, loanID)
}

func (h *Handler) ReturnLoan(ctx context.Context, req *ogen.LoanReturnRequest, params ogen.ReturnLoanParams) (*ogen.Loan, error) {
	loanID, err := canonicalUUID(params.LoanId)
	if err != nil {
		return nil, err
	}
	cmd := publiccommands.ReturnLoan{
		LoanID:     loanID,
		Condition:  req.Condition,
		ReturnedAt: timestampOrNow(req.ReturnedAt),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, err
	}
	return h.loadLoan(ctx, loanID)
}

func (h *Handler) GetLoan(ctx context.Context, params ogen.GetLoanParams) (*ogen.Loan, error) {
	loanID, err := canonicalUUID(params.LoanId)
	if err != nil {
		return nil, err
	}
	return h.loadLoan(ctx, loanID)
}

func (h *Handler) GetLateFee(ctx context.Context, params ogen.GetLateFeeParams) (*ogen.LateFee, error) {
	loanID, err := canonicalUUID(params.LoanId)
	if err != nil {
		return nil, err
	}
	view, err := query.Execute[publicqueries.LateFeeView](ctx, h.queries, publicqueries.GetLateFee{LoanID: loanID})
	if err != nil {
		return nil, err
	}
	return &ogen.LateFee{
		LoanID:      view.LoanID,
		PatronID:    view.PatronID,
		AmountCents: view.AmountCents,
		OverdueDays: view.OverdueDays,
		AssessedAt:  view.AssessedAt,
	}, nil
}

func (h *Handler) loadLoan(ctx context.Context, loanID string) (*ogen.Loan, error) {
	view, err := query.Execute[publicqueries.LoanView](ctx, h.queries, publicqueries.GetLoan{LoanID: loanID})
	if err != nil {
		return nil, err
	}
	response := loanResponse(view)
	return &response, nil
}

func loanResponse(view publicqueries.LoanView) ogen.Loan {
	response := ogen.Loan{
		LoanID:       view.LoanID,
		CopyID:       view.CopyID,
		PatronID:     view.PatronID,
		Status:       ogen.LoanStatus(view.Status),
		CheckedOutAt: view.CheckedOutAt,
		DueAt:        view.DueAt,
		ReturnedAt:   ogen.NilDateTime{Null: true},
		Condition:    ogen.NilString{Null: true},
		OverdueDays:  ogen.NilInt64{Null: true},
		LateFeeCents: ogen.NilInt64{Null: true},
	}
	if view.ReturnedAt != nil {
		response.ReturnedAt = ogen.NewNilDateTime(*view.ReturnedAt)
	}
	if view.Condition != "" {
		response.Condition = ogen.NewNilString(view.Condition)
	}
	if view.OverdueDays != nil {
		response.OverdueDays = ogen.NewNilInt64(*view.OverdueDays)
	}
	if view.LateFeeCents != nil {
		response.LateFeeCents = ogen.NewNilInt64(*view.LateFeeCents)
	}
	return response
}
