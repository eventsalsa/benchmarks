package httpdelivery

import (
	"context"
	"strings"
	"time"

	"eventsalsa.dev/cqrs/query"

	ogenapi "library-loans/internal/delivery/http/ogen"
	"library-loans/internal/lending/public"
	"library-loans/internal/lending/public/commands"
	"library-loans/internal/lending/public/queries"
)

func toLoanResponse(v queries.LoanView) *ogenapi.LoanResponse {
	resp := &ogenapi.LoanResponse{
		LoanID:      v.LoanID,
		CopyID:      v.CopyID,
		PatronID:    v.PatronID,
		Status:      v.Status,
		BorrowedAt:  v.BorrowedAt.UTC(),
		DueAt:       v.DueAt.UTC(),
		Condition:   v.Condition,
		OverdueDays: v.OverdueDays,
	}
	if v.ReturnedAt != nil {
		resp.ReturnedAt = ogenapi.NewOptNilDateTime(v.ReturnedAt.UTC())
	}
	return resp
}

func (h *Handler) OpenLoan(ctx context.Context, req *ogenapi.OpenLoanRequest) (ogenapi.OpenLoanRes, error) {
	loanID := strings.TrimSpace(req.LoanID)
	copyID := strings.TrimSpace(req.CopyID)
	patronID := strings.TrimSpace(req.PatronID)
	if hasNul(loanID, copyID, patronID) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	borrowedAt := time.Now().UTC()
	if req.BorrowedAt.Set && !req.BorrowedAt.Null {
		borrowedAt = req.BorrowedAt.Value.UTC()
	}
	var dueAt *time.Time
	if req.DueAt.Set && !req.DueAt.Null {
		t := req.DueAt.Value.UTC()
		dueAt = &t
	}
	err := h.cmdBus.Dispatch(ctx, commands.OpenLoanV1{
		LoanID:     loanID,
		CopyID:     copyID,
		PatronID:   patronID,
		BorrowedAt: borrowedAt,
		DueAt:      dueAt,
	})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[queries.LoanView](ctx, h.queryBus, queries.GetLoanV1{LoanID: loanID})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toLoanResponse(view), nil
}

func (h *Handler) GetLoan(ctx context.Context, params ogenapi.GetLoanParams) (ogenapi.GetLoanRes, error) {
	if hasNul(params.LoanId) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	view, err := query.Execute[queries.LoanView](ctx, h.queryBus, queries.GetLoanV1{LoanID: params.LoanId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toLoanResponse(view), nil
}

func (h *Handler) ReturnLoan(ctx context.Context, req *ogenapi.ReturnLoanRequest, params ogenapi.ReturnLoanParams) (ogenapi.ReturnLoanRes, error) {
	if hasNul(params.LoanId) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	returnedAt := time.Now().UTC()
	if req.ReturnedAt.Set && !req.ReturnedAt.Null {
		returnedAt = req.ReturnedAt.Value.UTC()
	}
	err := h.cmdBus.Dispatch(ctx, commands.ReturnLoanV1{
		LoanID:     params.LoanId,
		Condition:  string(req.Condition),
		ReturnedAt: returnedAt,
	})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[queries.LoanView](ctx, h.queryBus, queries.GetLoanV1{LoanID: params.LoanId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toLoanResponse(view), nil
}

func (h *Handler) ListLateFeesByLoan(ctx context.Context, params ogenapi.ListLateFeesByLoanParams) (ogenapi.ListLateFeesByLoanRes, error) {
	if hasNul(params.LoanId) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	views, err := query.Execute[[]queries.LateFeeView](ctx, h.queryBus, queries.ListLateFeesByLoanV1{LoanID: params.LoanId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	out := make(ogenapi.ListLateFeesByLoanOKApplicationJSON, 0, len(views))
	for _, v := range views {
		item := ogenapi.LateFeeResponse{
			LateFeeID:   v.LateFeeID,
			LoanID:      v.LoanID,
			PatronID:    v.PatronID,
			OverdueDays: v.OverdueDays,
			AmountCents: v.AmountCents,
			Status:      v.Status,
			AssessedAt:  v.AssessedAt.UTC(),
		}
		if v.PaidAt != nil {
			item.PaidAt = ogenapi.NewOptNilDateTime(v.PaidAt.UTC())
		}
		out = append(out, item)
	}
	return &out, nil
}

func (h *Handler) ListAuditEntriesByLoan(ctx context.Context, params ogenapi.ListAuditEntriesByLoanParams) (ogenapi.ListAuditEntriesByLoanRes, error) {
	if hasNul(params.LoanId) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	views, err := query.Execute[[]queries.AuditEntryView](ctx, h.queryBus, queries.ListAuditEntriesByLoanV1{LoanID: params.LoanId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	out := make(ogenapi.ListAuditEntriesByLoanOKApplicationJSON, 0, len(views))
	for _, v := range views {
		out = append(out, ogenapi.AuditEntryResponse{
			AuditID:     v.AuditID,
			LoanID:      v.LoanID,
			CopyID:      v.CopyID,
			PatronID:    v.PatronID,
			Condition:   v.Condition,
			OverdueDays: v.OverdueDays,
			RecordedAt:  v.RecordedAt.UTC(),
		})
	}
	return &out, nil
}

func (h *Handler) PayLateFee(ctx context.Context, params ogenapi.PayLateFeeParams) (ogenapi.PayLateFeeRes, error) {
	if hasNul(params.LateFeeId) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	err := h.cmdBus.Dispatch(ctx, commands.PayLateFeeV1{
		LateFeeID: params.LateFeeId,
		PaidAt:    time.Now().UTC(),
	})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return &ogenapi.StatusResponse{Status: "paid"}, nil
}
