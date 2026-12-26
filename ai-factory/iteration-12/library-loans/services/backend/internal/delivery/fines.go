package delivery

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	finescommandsv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/commands/v1"
	finesqueriesv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

func toFineResponse(v *finesqueriesv1.FineView) oas.FineResponse {
	resp := oas.FineResponse{
		FineID:      v.GetFineId(),
		LoanID:      v.GetLoanId(),
		PatronID:    v.GetPatronId(),
		OverdueDays: v.GetOverdueDays(),
		AmountCents: v.GetAmountCents(),
		Status:      v.GetStatus(),
	}
	if ts := v.GetAssessedAt(); ts != nil && ts.IsValid() {
		resp.AssessedAt = ts.AsTime().UTC()
	}
	if ts := v.GetPaidAt(); ts != nil && ts.IsValid() {
		resp.PaidAt.SetTo(ts.AsTime().UTC())
	} else {
		resp.PaidAt.SetToNull()
	}
	return resp
}

func (h *Handler) GetFine(ctx context.Context, params oas.GetFineParams) (oas.GetFineRes, error) {
	view, err := query.Execute[*finesqueriesv1.FineView](ctx, h.qryBus, &finesqueriesv1.GetFine{FineId: params.FineId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toFineResponse(view)
	return &r, nil
}

func (h *Handler) ListPatronFines(ctx context.Context, params oas.ListPatronFinesParams) (oas.ListPatronFinesRes, error) {
	list, err := query.Execute[*finesqueriesv1.FineList](ctx, h.qryBus, &finesqueriesv1.ListPatronFines{PatronId: params.PatronId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	out := make(oas.ListPatronFinesOKApplicationJSON, 0, len(list.GetFines()))
	for _, f := range list.GetFines() {
		out = append(out, toFineResponse(f))
	}
	return &out, nil
}

func (h *Handler) PayFine(ctx context.Context, params oas.PayFineParams) (oas.PayFineRes, error) {
	if err := h.cmdBus.Dispatch(ctx, &finescommandsv1.PayFine{FineId: params.FineId}); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*finesqueriesv1.FineView](ctx, h.qryBus, &finesqueriesv1.GetFine{FineId: params.FineId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	r := toFineResponse(view)
	return &r, nil
}
