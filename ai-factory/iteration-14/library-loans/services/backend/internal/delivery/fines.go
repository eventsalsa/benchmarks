package delivery

import (
	"context"
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	finespub "github.com/example/library-loans/services/backend/internal/component/fines/public"
	cmdv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/commands/v1"
	qryv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/queries/v1"
	openapi "github.com/example/library-loans/services/backend/internal/delivery/openapi/v1"
)

func (h *Handler) GetFine(ctx context.Context, params openapi.GetFineParams) (openapi.GetFineRes, error) {
	view, err := query.Execute[*qryv1.FineView](ctx, h.finesQry, &qryv1.GetFine{FineId: params.FineID.String()})
	if err != nil {
		if errors.Is(err, finespub.ErrNotFound) {
			if p, ok := PrincipalFromContext(ctx); ok && p.Role == RolePatron {
				return &openapi.GetFineForbidden{Error: errDetail("forbidden", "insufficient permissions")}, nil
			}
			return &openapi.GetFineNotFound{Error: errDetail("not_found", "resource not found")}, nil
		}
		if errors.Is(err, finespub.ErrInvalidRequest) {
			return &openapi.GetFineBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
		}
		return nil, err
	}
	if !requireSelfOrStaff(ctx, view.GetPatronId()) {
		return &openapi.GetFineForbidden{Error: errDetail("forbidden", "insufficient permissions")}, nil
	}
	return toOAPIFine(view), nil
}

func (h *Handler) ListPatronFines(ctx context.Context, params openapi.ListPatronFinesParams) (openapi.ListPatronFinesRes, error) {
	patronID := params.PatronID.String()
	if !requireSelfOrStaff(ctx, patronID) {
		return &openapi.ListPatronFinesForbidden{Error: errDetail("forbidden", "insufficient permissions")}, nil
	}
	q := &qryv1.ListPatronFines{
		PatronId: patronID,
		Limit:    clampInt32(params.Limit.Or(50)),
		Offset:   clampInt32(params.Offset.Or(0)),
	}
	if params.Status.Set {
		s := string(params.Status.Value)
		q.Status = &s
	}
	resp, err := query.Execute[*qryv1.ListPatronFinesResponse](ctx, h.finesQry, q)
	if err != nil {
		return nil, err
	}
	out := make([]openapi.FineResponse, 0, len(resp.GetFines()))
	for _, f := range resp.GetFines() {
		out = append(out, *toOAPIFine(f))
	}
	return &openapi.ListFinesResponse{Fines: out, Total: int(resp.GetTotal())}, nil
}

func (h *Handler) PayFine(ctx context.Context, params openapi.PayFineParams) (openapi.PayFineRes, error) {
	id := params.FineID.String()
	err := h.finesCmd.Dispatch(ctx, &cmdv1.PayFine{
		FineId: id,
		PaidAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, finespub.ErrInvalidRequest):
				return &openapi.PayFineBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, finespub.ErrNotFound):
				return &openapi.PayFineNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, finespub.ErrConflict):
				return &openapi.PayFineConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	view, err := query.Execute[*qryv1.FineView](ctx, h.finesQry, &qryv1.GetFine{FineId: id})
	if err != nil {
		return nil, err
	}
	return toOAPIFine(view), nil
}

func (h *Handler) WaiveFine(ctx context.Context, req *openapi.WaiveFineRequest, params openapi.WaiveFineParams) (openapi.WaiveFineRes, error) {
	id := params.FineID.String()
	err := h.finesCmd.Dispatch(ctx, &cmdv1.WaiveFine{
		FineId:   id,
		Reason:   req.Reason,
		WaivedAt: timestamppb.New(time.Now().UTC()),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, finespub.ErrInvalidRequest):
				return &openapi.WaiveFineBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, finespub.ErrNotFound):
				return &openapi.WaiveFineNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, finespub.ErrConflict):
				return &openapi.WaiveFineConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	view, err := query.Execute[*qryv1.FineView](ctx, h.finesQry, &qryv1.GetFine{FineId: id})
	if err != nil {
		return nil, err
	}
	return toOAPIFine(view), nil
}

func toOAPIFine(f *qryv1.FineView) *openapi.FineResponse {
	r := &openapi.FineResponse{
		FineID:      mustParseUUID(f.GetFineId()),
		LoanID:      mustParseUUID(f.GetLoanId()),
		PatronID:    mustParseUUID(f.GetPatronId()),
		CopyID:      mustParseUUID(f.GetCopyId()),
		OverdueDays: f.GetOverdueDays(),
		AmountCents: f.GetAmountCents(),
		Currency:    f.GetCurrency(),
		Status:      openapi.FineResponseStatus(f.GetStatus()),
		AssessedAt:  f.GetAssessedAt().AsTime().UTC(),
		Version:     f.GetVersion(),
	}
	if f.WaiveReason != nil {
		r.WaiveReason = openapi.NewOptNilString(*f.WaiveReason)
	} else {
		r.WaiveReason.SetToNull()
	}
	if f.GetSettledAt() != nil && f.GetSettledAt().IsValid() {
		r.SettledAt = openapi.NewOptNilDateTime(f.GetSettledAt().AsTime().UTC())
	} else {
		r.SettledAt.SetToNull()
	}
	return r
}
