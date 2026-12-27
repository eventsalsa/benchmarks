package delivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	loanspub "github.com/example/library-loans/services/backend/internal/component/loans/public"
	cmdv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/commands/v1"
	qryv1 "github.com/example/library-loans/services/backend/internal/component/loans/public/queries/v1"
	openapi "github.com/example/library-loans/services/backend/internal/delivery/openapi/v1"
)

func (h *Handler) CheckoutCopy(ctx context.Context, req *openapi.CheckoutCopyRequest) (openapi.CheckoutCopyRes, error) {
	id := uuid.New().String()
	if req.LoanID.Set {
		id = req.LoanID.Value.String()
	}
	checkedOutAt := time.Now().UTC()
	if req.CheckedOutAt.Set {
		checkedOutAt = req.CheckedOutAt.Value.UTC()
	}
	err := h.loansCmd.Dispatch(ctx, &cmdv1.CheckoutCopy{
		LoanId:       id,
		PatronId:     req.PatronID.String(),
		CopyId:       req.CopyID.String(),
		CheckedOutAt: timestamppb.New(checkedOutAt),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, loanspub.ErrInvalidRequest):
				return &openapi.CheckoutCopyBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, loanspub.ErrConflict):
				return &openapi.CheckoutCopyConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	view, err := query.Execute[*qryv1.LoanView](ctx, h.loansQry, &qryv1.GetLoan{LoanId: id})
	if err != nil {
		return nil, err
	}
	return toOAPILoan(view), nil
}

func (h *Handler) ReturnCopy(ctx context.Context, req *openapi.ReturnCopyRequest, params openapi.ReturnCopyParams) (openapi.ReturnCopyRes, error) {
	id := params.LoanID.String()
	returnedAt := time.Now().UTC()
	if req.ReturnedAt.Set {
		returnedAt = req.ReturnedAt.Value.UTC()
	}
	err := h.loansCmd.Dispatch(ctx, &cmdv1.ReturnCopy{
		LoanId:     id,
		Damaged:    req.Damaged,
		ReturnedAt: timestamppb.New(returnedAt),
	})
	if err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, loanspub.ErrInvalidRequest):
				return &openapi.ReturnCopyBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
			case errors.Is(err, loanspub.ErrNotFound):
				return &openapi.ReturnCopyNotFound{Error: errDetail("not_found", "resource not found")}, nil
			case errors.Is(err, loanspub.ErrConflict):
				return &openapi.ReturnCopyConflict{Error: errDetail("conflict", "request conflicts with current state")}, nil
			}
		}
		return nil, err
	}
	view, err := query.Execute[*qryv1.LoanView](ctx, h.loansQry, &qryv1.GetLoan{LoanId: id})
	if err != nil {
		return nil, err
	}
	return toOAPILoan(view), nil
}

func (h *Handler) GetLoan(ctx context.Context, params openapi.GetLoanParams) (openapi.GetLoanRes, error) {
	view, err := query.Execute[*qryv1.LoanView](ctx, h.loansQry, &qryv1.GetLoan{LoanId: params.LoanID.String()})
	if err != nil {
		if errors.Is(err, loanspub.ErrNotFound) {
			if p, ok := PrincipalFromContext(ctx); ok && p.Role == RolePatron {
				return &openapi.GetLoanForbidden{Error: errDetail("forbidden", "insufficient permissions")}, nil
			}
			return &openapi.GetLoanNotFound{Error: errDetail("not_found", "resource not found")}, nil
		}
		if errors.Is(err, loanspub.ErrInvalidRequest) {
			return &openapi.GetLoanBadRequest{Error: errDetail("invalid_request", "invalid request")}, nil
		}
		return nil, err
	}
	if !requireSelfOrStaff(ctx, view.GetPatronId()) {
		return &openapi.GetLoanForbidden{Error: errDetail("forbidden", "insufficient permissions")}, nil
	}
	return toOAPILoan(view), nil
}

func (h *Handler) ListPatronLoans(ctx context.Context, params openapi.ListPatronLoansParams) (openapi.ListPatronLoansRes, error) {
	patronID := params.PatronID.String()
	if !requireSelfOrStaff(ctx, patronID) {
		return &openapi.ListPatronLoansForbidden{Error: errDetail("forbidden", "insufficient permissions")}, nil
	}
	q := &qryv1.ListPatronLoans{
		PatronId: patronID,
		Limit:    clampInt32(params.Limit.Or(50)),
		Offset:   clampInt32(params.Offset.Or(0)),
	}
	if params.Status.Set {
		s := string(params.Status.Value)
		q.Status = &s
	}
	resp, err := query.Execute[*qryv1.ListPatronLoansResponse](ctx, h.loansQry, q)
	if err != nil {
		return nil, err
	}
	out := make([]openapi.LoanResponse, 0, len(resp.GetLoans()))
	for _, l := range resp.GetLoans() {
		out = append(out, *toOAPILoan(l))
	}
	return &openapi.ListLoansResponse{Loans: out, Total: int(resp.GetTotal())}, nil
}

func toOAPILoan(l *qryv1.LoanView) *openapi.LoanResponse {
	r := &openapi.LoanResponse{
		LoanID:       mustParseUUID(l.GetLoanId()),
		PatronID:     mustParseUUID(l.GetPatronId()),
		CopyID:       mustParseUUID(l.GetCopyId()),
		Status:       openapi.LoanResponseStatus(l.GetStatus()),
		CheckedOutAt: l.GetCheckedOutAt().AsTime().UTC(),
		DueAt:        l.GetDueAt().AsTime().UTC(),
		OverdueDays:  l.GetOverdueDays(),
		Damaged:      l.GetDamaged(),
		Version:      l.GetVersion(),
	}
	if l.GetReturnedAt() != nil && l.GetReturnedAt().IsValid() {
		r.ReturnedAt = openapi.NewOptNilDateTime(l.GetReturnedAt().AsTime().UTC())
	} else {
		r.ReturnedAt.SetToNull()
	}
	return r
}
