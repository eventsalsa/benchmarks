package delivery

import (
	"context"
	"net/http"

	"eventsalsa.dev/cqrs/query"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	catalogqueriesv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
	lendingcommandsv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/commands/v1"
	lendingqueriesv1 "github.com/example/library-loans/services/backend/internal/component/lending/public/queries/v1"
	patronsqueriesv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

func toLoanResponse(v *lendingqueriesv1.LoanView) oas.LoanResponse {
	resp := oas.LoanResponse{
		LoanID:      v.GetLoanId(),
		PatronID:    v.GetPatronId(),
		CopyID:      v.GetCopyId(),
		Status:      v.GetStatus(),
		Damaged:     v.GetDamaged(),
		OverdueDays: v.GetOverdueDays(),
	}
	if ts := v.GetCheckedOutAt(); ts != nil && ts.IsValid() {
		resp.CheckedOutAt = ts.AsTime().UTC()
	}
	if ts := v.GetDueAt(); ts != nil && ts.IsValid() {
		resp.DueAt = ts.AsTime().UTC()
	}
	if ts := v.GetReturnedAt(); ts != nil && ts.IsValid() {
		resp.ReturnedAt.SetTo(ts.AsTime().UTC())
	} else {
		resp.ReturnedAt.SetToNull()
	}
	return resp
}

func (h *Handler) CheckoutCopy(ctx context.Context, req *oas.CheckoutCopyRequest) (oas.CheckoutCopyRes, error) {
	patron, err := query.Execute[*patronsqueriesv1.PatronView](ctx, h.qryBus, &patronsqueriesv1.GetPatron{PatronId: req.PatronID})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	if patron.GetErased() {
		return &oas.ErrorResponseStatusCode{StatusCode: http.StatusGone, Response: oas.ErrorResponse{Error: "resource unavailable"}}, nil
	}
	if patron.GetSuspended() {
		return &oas.ErrorResponseStatusCode{StatusCode: http.StatusConflict, Response: oas.ErrorResponse{Error: "conflict"}}, nil
	}
	copyView, err := query.Execute[*catalogqueriesv1.CopyView](ctx, h.qryBus, &catalogqueriesv1.GetCopy{CopyId: req.CopyID})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	if copyView.GetStatus() != "available" {
		return &oas.ErrorResponseStatusCode{StatusCode: http.StatusConflict, Response: oas.ErrorResponse{Error: "conflict"}}, nil
	}

	id := uuid.NewString()
	cmd := &lendingcommandsv1.CheckoutCopy{
		LoanId:   id,
		PatronId: req.PatronID,
		CopyId:   req.CopyID,
	}
	if req.DueAt.IsSet() {
		cmd.DueAt = timestamppb.New(req.DueAt.Value.UTC())
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*lendingqueriesv1.LoanView](ctx, h.qryBus, &lendingqueriesv1.GetLoan{LoanId: id})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toLoanResponse(view)
	return &r, nil
}

func (h *Handler) ReturnCopy(ctx context.Context, req *oas.ReturnCopyRequest, params oas.ReturnCopyParams) (oas.ReturnCopyRes, error) {
	cmd := &lendingcommandsv1.ReturnCopy{
		LoanId:  params.LoanId,
		Damaged: req.Damaged.Or(false),
	}
	if req.ReturnedAt.IsSet() {
		cmd.ReturnedAt = timestamppb.New(req.ReturnedAt.Value.UTC())
	}
	if err := h.cmdBus.Dispatch(ctx, cmd); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*lendingqueriesv1.LoanView](ctx, h.qryBus, &lendingqueriesv1.GetLoan{LoanId: params.LoanId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toLoanResponse(view)
	return &r, nil
}

func (h *Handler) GetLoan(ctx context.Context, params oas.GetLoanParams) (oas.GetLoanRes, error) {
	view, err := query.Execute[*lendingqueriesv1.LoanView](ctx, h.qryBus, &lendingqueriesv1.GetLoan{LoanId: params.LoanId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toLoanResponse(view)
	return &r, nil
}

func (h *Handler) ListPatronLoans(ctx context.Context, params oas.ListPatronLoansParams) (oas.ListPatronLoansRes, error) {
	list, err := query.Execute[*lendingqueriesv1.LoanList](ctx, h.qryBus, &lendingqueriesv1.ListPatronLoans{PatronId: params.PatronId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	out := make(oas.ListPatronLoansOKApplicationJSON, 0, len(list.GetLoans()))
	for _, l := range list.GetLoans() {
		out = append(out, toLoanResponse(l))
	}
	return &out, nil
}
