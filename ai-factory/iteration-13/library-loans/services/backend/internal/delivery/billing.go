package delivery

import (
	"context"
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	billingpub "github.com/example/library-loans/services/backend/internal/component/billing/public"
	billingcmds "github.com/example/library-loans/services/backend/internal/component/billing/public/commands/v1"
	billingqueries "github.com/example/library-loans/services/backend/internal/component/billing/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
	"github.com/example/library-loans/services/backend/internal/shared/auth"
)

func toOASFine(v *billingqueries.FineView) *oas.Fine {
	f := &oas.Fine{
		FineID:      uuid.MustParse(v.GetFineId()),
		LoanID:      uuid.MustParse(v.GetLoanId()),
		PatronID:    uuid.MustParse(v.GetPatronId()),
		CopyID:      uuid.MustParse(v.GetCopyId()),
		OverdueDays: v.GetOverdueDays(),
		AmountCents: v.GetAmountCents(),
		Currency:    v.GetCurrency(),
		Status:      v.GetStatus(),
		AssessedAt:  v.GetAssessedAt().AsTime().UTC(),
	}
	if v.GetWaiverReason() != "" {
		f.WaiverReason = oas.NewOptString(v.GetWaiverReason())
	}
	if v.GetSettledAt() != nil {
		f.SettledAt = oas.NewOptDateTime(v.GetSettledAt().AsTime().UTC())
	}
	return f
}

func (s *Server) ListFines(ctx context.Context, params oas.ListFinesParams) (oas.ListFinesRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		r := oas.ListFinesUnauthorized(errUnauthorized())
		return &r, nil
	}
	patronID := ""
	if params.PatronID.IsSet() {
		patronID = params.PatronID.Value.String()
	}
	if isPatronOnly(claims) {
		if patronID != "" && patronID != claims.Subject {
			r := oas.ListFinesForbidden(errForbidden())
			return &r, nil
		}
		patronID = claims.Subject
	}
	loanID := ""
	if params.LoanID.IsSet() {
		loanID = params.LoanID.Value.String()
	}
	res, err := query.Execute[*billingqueries.ListFinesResult](ctx, s.queryBus, &billingqueries.ListFines{
		PatronId: patronID,
		LoanId:   loanID,
		Status:   params.Status.Or(""),
		Limit:    params.Limit.Or(50),
		Offset:   params.Offset.Or(0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]oas.Fine, 0, len(res.GetItems()))
	for _, it := range res.GetItems() {
		items = append(items, *toOASFine(it))
	}
	return &oas.FineListResponse{Items: items, Total: res.GetTotal()}, nil
}

func (s *Server) GetFine(ctx context.Context, params oas.GetFineParams) (oas.GetFineRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		r := oas.GetFineUnauthorized(errUnauthorized())
		return &r, nil
	}
	view, err := query.Execute[*billingqueries.FineView](ctx, s.queryBus, &billingqueries.GetFine{FineId: params.FineID.String()})
	if err != nil {
		if errors.Is(err, billingpub.ErrNotFound) {
			r := oas.GetFineNotFound(errNotFound())
			return &r, nil
		}
		return nil, err
	}
	if isPatronOnly(claims) && view.GetPatronId() != claims.Subject {
		r := oas.GetFineForbidden(errForbidden())
		return &r, nil
	}
	return toOASFine(view), nil
}

func (s *Server) PayFine(ctx context.Context, params oas.PayFineParams) (oas.PayFineRes, error) {
	cmd := &billingcmds.PayFine{
		FineId: params.FineID.String(),
		PaidAt: timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, billingpub.ErrNotFound):
				r := oas.PayFineNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, billingpub.ErrConflict):
				r := oas.PayFineConflict(errConflict())
				return &r, nil
			}
			r := oas.PayFineBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*billingqueries.FineView](ctx, s.queryBus, &billingqueries.GetFine{FineId: params.FineID.String()})
	if err != nil {
		return nil, err
	}
	return toOASFine(view), nil
}

func (s *Server) WaiveFine(ctx context.Context, req *oas.ReasonRequest, params oas.WaiveFineParams) (oas.WaiveFineRes, error) {
	cmd := &billingcmds.WaiveFine{
		FineId:   params.FineID.String(),
		Reason:   req.Reason,
		WaivedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, billingpub.ErrNotFound):
				r := oas.WaiveFineNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, billingpub.ErrConflict):
				r := oas.WaiveFineConflict(errConflict())
				return &r, nil
			case errors.Is(err, billingpub.ErrInvalidInput):
				r := oas.WaiveFineUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.WaiveFineBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*billingqueries.FineView](ctx, s.queryBus, &billingqueries.GetFine{FineId: params.FineID.String()})
	if err != nil {
		return nil, err
	}
	return toOASFine(view), nil
}
