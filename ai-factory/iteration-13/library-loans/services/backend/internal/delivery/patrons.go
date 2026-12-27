package delivery

import (
	"context"
	"errors"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	patronspub "github.com/example/library-loans/services/backend/internal/component/patrons/public"
	patronscmds "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
	patronsqueries "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
	"github.com/example/library-loans/services/backend/internal/shared/auth"
)

func toOASPatron(v *patronsqueries.PatronView) *oas.Patron {
	p := &oas.Patron{
		PatronID:         uuid.MustParse(v.GetPatronId()),
		MembershipNumber: v.GetMembershipNumber(),
		FullName:         v.GetFullName(),
		Status:           v.GetStatus(),
		Email:            v.GetEmail(),
		Phone:            v.GetPhone(),
		Address:          v.GetAddress(),
		RegisteredAt:     v.GetRegisteredAt().AsTime().UTC(),
		UpdatedAt:        v.GetUpdatedAt().AsTime().UTC(),
	}
	if v.GetSuspensionReason() != "" {
		p.SuspensionReason = oas.NewOptString(v.GetSuspensionReason())
	}
	return p
}

func (s *Server) RegisterPatron(ctx context.Context, req *oas.RegisterPatronRequest) (oas.RegisterPatronRes, error) {
	id := uuid.New()
	if req.PatronID.IsSet() {
		id = req.PatronID.Value
	}
	cmd := &patronscmds.RegisterPatron{
		PatronId:         id.String(),
		MembershipNumber: req.MembershipNumber,
		FullName:         req.FullName,
		Email:            req.Email,
		Phone:            req.Phone,
		Address:          req.Address,
		RegisteredAt:     timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrConflict):
				r := oas.RegisterPatronConflict(errConflict())
				return &r, nil
			case errors.Is(err, patronspub.ErrInvalidInput):
				r := oas.RegisterPatronUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.RegisterPatronBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*patronsqueries.PatronView](ctx, s.queryBus, &patronsqueries.GetPatron{PatronId: id.String()})
	if err != nil {
		return nil, err
	}
	return toOASPatron(view), nil
}

func (s *Server) ListPatrons(ctx context.Context, params oas.ListPatronsParams) (oas.ListPatronsRes, error) {
	res, err := query.Execute[*patronsqueries.ListPatronsResult](ctx, s.queryBus, &patronsqueries.ListPatrons{
		Status: params.Status.Or(""),
		Email:  params.Email.Or(""),
		Limit:  params.Limit.Or(50),
		Offset: params.Offset.Or(0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]oas.Patron, 0, len(res.GetItems()))
	for _, it := range res.GetItems() {
		items = append(items, *toOASPatron(it))
	}
	return &oas.PatronListResponse{Items: items, Total: res.GetTotal()}, nil
}

func (s *Server) GetPatron(ctx context.Context, params oas.GetPatronParams) (oas.GetPatronRes, error) {
	claims, ok := auth.ClaimsFromContext(ctx)
	if !ok {
		r := oas.GetPatronUnauthorized(errUnauthorized())
		return &r, nil
	}
	if isPatronWithoutLibrarian(claims) && claims.Subject != params.PatronID.String() {
		r := oas.GetPatronForbidden(errForbidden())
		return &r, nil
	}
	view, err := query.Execute[*patronsqueries.PatronView](ctx, s.queryBus, &patronsqueries.GetPatron{
		PatronId: params.PatronID.String(),
	})
	if err != nil {
		if errors.Is(err, patronspub.ErrNotFound) {
			r := oas.GetPatronNotFound(errNotFound())
			return &r, nil
		}
		return nil, err
	}
	return toOASPatron(view), nil
}

func (s *Server) UpdatePatronContact(ctx context.Context, req *oas.UpdatePatronContactRequest, params oas.UpdatePatronContactParams) (oas.UpdatePatronContactRes, error) {
	cmd := &patronscmds.UpdatePatronContact{
		PatronId:  params.PatronID.String(),
		Email:     req.Email,
		Phone:     req.Phone,
		Address:   req.Address,
		UpdatedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrNotFound):
				r := oas.UpdatePatronContactNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, patronspub.ErrConflict), errors.Is(err, patronspub.ErrErased):
				r := oas.UpdatePatronContactConflict(errConflict())
				return &r, nil
			case errors.Is(err, patronspub.ErrInvalidInput):
				r := oas.UpdatePatronContactUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.UpdatePatronContactBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*patronsqueries.PatronView](ctx, s.queryBus, &patronsqueries.GetPatron{PatronId: params.PatronID.String()})
	if err != nil {
		return nil, err
	}
	return toOASPatron(view), nil
}

func (s *Server) SuspendPatron(ctx context.Context, req *oas.ReasonRequest, params oas.SuspendPatronParams) (oas.SuspendPatronRes, error) {
	cmd := &patronscmds.SuspendPatron{
		PatronId:    params.PatronID.String(),
		Reason:      req.Reason,
		SuspendedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrNotFound):
				r := oas.SuspendPatronNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, patronspub.ErrConflict), errors.Is(err, patronspub.ErrErased):
				r := oas.SuspendPatronConflict(errConflict())
				return &r, nil
			case errors.Is(err, patronspub.ErrInvalidInput):
				r := oas.SuspendPatronUnprocessableEntity(errUnprocessable())
				return &r, nil
			}
			r := oas.SuspendPatronBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*patronsqueries.PatronView](ctx, s.queryBus, &patronsqueries.GetPatron{PatronId: params.PatronID.String()})
	if err != nil {
		return nil, err
	}
	return toOASPatron(view), nil
}

func (s *Server) ReinstatePatron(ctx context.Context, params oas.ReinstatePatronParams) (oas.ReinstatePatronRes, error) {
	cmd := &patronscmds.ReinstatePatron{
		PatronId:     params.PatronID.String(),
		ReinstatedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrNotFound):
				r := oas.ReinstatePatronNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, patronspub.ErrConflict), errors.Is(err, patronspub.ErrErased):
				r := oas.ReinstatePatronConflict(errConflict())
				return &r, nil
			}
			r := oas.ReinstatePatronBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*patronsqueries.PatronView](ctx, s.queryBus, &patronsqueries.GetPatron{PatronId: params.PatronID.String()})
	if err != nil {
		return nil, err
	}
	return toOASPatron(view), nil
}

func (s *Server) ErasePatron(ctx context.Context, params oas.ErasePatronParams) (oas.ErasePatronRes, error) {
	cmd := &patronscmds.ErasePatron{
		PatronId: params.PatronID.String(),
		ErasedAt: timestamppb.New(time.Now().UTC()),
	}
	if err := s.cmdBus.Dispatch(ctx, cmd); err != nil {
		if command.IsRejected(err) {
			switch {
			case errors.Is(err, patronspub.ErrNotFound):
				r := oas.ErasePatronNotFound(errNotFound())
				return &r, nil
			case errors.Is(err, patronspub.ErrConflict), errors.Is(err, patronspub.ErrErased):
				r := oas.ErasePatronConflict(errConflict())
				return &r, nil
			}
			r := oas.ErasePatronBadRequest(errBadRequest())
			return &r, nil
		}
		return nil, err
	}
	view, err := query.Execute[*patronsqueries.PatronView](ctx, s.queryBus, &patronsqueries.GetPatron{PatronId: params.PatronID.String()})
	if err != nil {
		return nil, err
	}
	return toOASPatron(view), nil
}
