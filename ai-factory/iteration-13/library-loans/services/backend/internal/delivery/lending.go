package delivery

import (
	"context"
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	lendingpub "github.com/example/library-loans/services/backend/internal/component/lending/public"
	lendingcmds "github.com/example/library-loans/services/backend/internal/component/lending/public/commands/v1"
	lendingqueries "github.com/example/library-loans/services/backend/internal/component/lending/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
	"github.com/example/library-loans/services/backend/internal/shared/auth"
)

func toOASLoan(v *lendingqueries.LoanView) *oas.Loan {
	l := &oas.Loan{
		LoanID:       uuid.MustParse(v.GetLoanId()),
		PatronID:     uuid.MustParse(v.GetPatronId()),
		CopyID:       uuid.MustParse(v.GetCopyId()),
		Status:       v.GetStatus(),
		CheckedOutAt: v.GetCheckedOutAt().AsTime().UTC(),
		DueAt:        v.GetDueAt().AsTime().UTC(),
		OverdueDays:  v.GetOverdueDays(),
	}
	if v.GetReturnedAt() != nil {
		l.ReturnedAt = oas.NewOptDateTime(v.GetReturnedAt().AsTime().UTC())
	}
	if v.GetReturnCondition() != "" {
		l.ReturnCondition = oas.NewOptString(v.GetReturnCondition())
	}
	if v.GetNotes() != "" {
		l.Notes = oas.NewOptString(v.GetNotes())
	}
	return l
}

func (s *Server) CheckoutCopy(ctx context.Context, req *oas.CheckoutCopyRequest) (oas.CheckoutCopyRes, error) {
	id := uuid.New()
	if req.LoanID.IsSet() {
		id = req.LoanID.Value
	}
	cmd := &lendingcmds.CheckoutCopy{
		LoanId:       id.String(),
		PatronId:     req.PatronID.String(),
		CopyId:       req.CopyID.String(),
		CheckedOutAt: timestamppb.New(time.Now().UTC()),
	}
	if req.DueAt.IsSet() {
		cmd.DueAt = timestamppb.New(req.DueAt.Value.UTC())
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, lendingpub.ErrConflict), errors.Is(err, lendingpub.ErrIneligible):
				r := oas.CheckoutCopyConflict(errConflict())
				return &r, nil
			case errors.Is(err, lendingpub.ErrInvalidInput):
				r := oas.CheckoutCopyUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.CheckoutCopyBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*lendingqueries.LoanView](ctx, s.queryBus, &lendingqueries.GetLoan{LoanId: id.String()})
	if err != nil {
		return nil, err
	}
	return toOASLoan(view), nil
}

func (s *Server) ListLoans(ctx context.Context, params oas.ListLoansParams) (oas.ListLoansRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		r := oas.ListLoansUnauthorized(errUnauthorized())
		return &r, nil
	}
	patronID := ""
	if params.PatronID.IsSet() {
		patronID = params.PatronID.Value.String()
	}
	if isPatronOnly(claims) {
		if patronID != "" && patronID != claims.Subject {
			r := oas.ListLoansForbidden(errForbidden())
			return &r, nil
		}
		patronID = claims.Subject
	}
	copyID := ""
	if params.CopyID.IsSet() {
		copyID = params.CopyID.Value.String()
	}
	res, err := query.Execute[*lendingqueries.ListLoansResult](ctx, s.queryBus, &lendingqueries.ListLoans{
		PatronId: patronID,
		CopyId:   copyID,
		Status:   params.Status.Or(""),
		Limit:    params.Limit.Or(50),
		Offset:   params.Offset.Or(0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]oas.Loan, 0, len(res.GetItems()))
	for _, it := range res.GetItems() {
		items = append(items, *toOASLoan(it))
	}
	return &oas.LoanListResponse{Items: items, Total: res.GetTotal()}, nil
}

func (s *Server) GetLoan(ctx context.Context, params oas.GetLoanParams) (oas.GetLoanRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		r := oas.GetLoanUnauthorized(errUnauthorized())
		return &r, nil
	}
	view, err := query.Execute[*lendingqueries.LoanView](ctx, s.queryBus, &lendingqueries.GetLoan{LoanId: params.LoanID.String()})
	if err != nil {
		if errors.Is(err, lendingpub.ErrNotFound) {
			r := oas.GetLoanNotFound(errNotFound())
			return &r, nil
		}
		return nil, err
	}
	if isPatronOnly(claims) && view.GetPatronId() != claims.Subject {
		r := oas.GetLoanForbidden(errForbidden())
		return &r, nil
	}
	return toOASLoan(view), nil
}

func (s *Server) ReturnCopy(ctx context.Context, req *oas.ReturnCopyRequest, params oas.ReturnCopyParams) (oas.ReturnCopyRes, error) {
	returnedAt := time.Now().UTC()
	if req.ReturnedAt.IsSet() {
		returnedAt = req.ReturnedAt.Value.UTC()
	}
	cmd := &lendingcmds.ReturnCopy{
		LoanId:     params.LoanID.String(),
		Condition:  req.Condition,
		Notes:      req.Notes.Or(""),
		ReturnedAt: timestamppb.New(returnedAt),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, lendingpub.ErrNotFound):
				r := oas.ReturnCopyNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, lendingpub.ErrConflict):
				r := oas.ReturnCopyConflict(errConflict())
				return &r, nil
			case errors.Is(err, lendingpub.ErrInvalidInput):
				r := oas.ReturnCopyUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.ReturnCopyBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*lendingqueries.LoanView](ctx, s.queryBus, &lendingqueries.GetLoan{LoanId: params.LoanID.String()})
	if err != nil {
		return nil, err
	}
	return toOASLoan(view), nil
}
