package delivery

import (
	"context"
	"net/http"

	"eventsalsa.dev/cqrs/query"
	"github.com/google/uuid"

	patronscommandsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/commands/v1"
	patronsqueriesv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

func toPatronResponse(v *patronsqueriesv1.PatronView) *oas.PatronResponse {
	resp := &oas.PatronResponse{
		PatronID:         v.GetPatronId(),
		FullName:         v.GetFullName(),
		Email:            v.GetEmail(),
		Phone:            v.GetPhone(),
		Address:          v.GetAddress(),
		Erased:           v.GetErased(),
		Suspended:        v.GetSuspended(),
		SuspensionReason: v.GetSuspensionReason(),
		UnpaidCents:      v.GetUnpaidCents(),
	}
	if ts := v.GetRegisteredAt(); ts != nil && ts.IsValid() {
		resp.RegisteredAt = ts.AsTime().UTC()
	}
	if ts := v.GetErasedAt(); ts != nil && ts.IsValid() {
		resp.ErasedAt.SetTo(ts.AsTime().UTC())
	} else {
		resp.ErasedAt.SetToNull()
	}
	return resp
}

func (h *Handler) RegisterPatron(ctx context.Context, req *oas.RegisterPatronRequest) (oas.RegisterPatronRes, error) {
	id := uuid.NewString()
	if err := h.cmdBus.Dispatch(ctx, &patronscommandsv1.RegisterPatron{
		PatronId: id,
		FullName: req.FullName,
		Email:    req.Email,
		Phone:    req.Phone,
		Address:  req.Address,
	}); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*patronsqueriesv1.PatronView](ctx, h.qryBus, &patronsqueriesv1.GetPatron{PatronId: id})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}

func (h *Handler) GetPatron(ctx context.Context, params oas.GetPatronParams) (oas.GetPatronRes, error) {
	view, err := query.Execute[*patronsqueriesv1.PatronView](ctx, h.qryBus, &patronsqueriesv1.GetPatron{PatronId: params.PatronId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}

func (h *Handler) GetPatronByEmail(ctx context.Context, params oas.GetPatronByEmailParams) (oas.GetPatronByEmailRes, error) {
	view, err := query.Execute[*patronsqueriesv1.PatronView](ctx, h.qryBus, &patronsqueriesv1.GetPatronByEmail{Email: params.Email})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}

func (h *Handler) UpdatePatronContact(ctx context.Context, req *oas.UpdatePatronContactRequest, params oas.UpdatePatronContactParams) (oas.UpdatePatronContactRes, error) {
	if err := h.cmdBus.Dispatch(ctx, &patronscommandsv1.UpdatePatronContact{
		PatronId: params.PatronId,
		Email:    req.Email,
		Phone:    req.Phone,
		Address:  req.Address,
	}); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*patronsqueriesv1.PatronView](ctx, h.qryBus, &patronsqueriesv1.GetPatron{PatronId: params.PatronId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}

func (h *Handler) ErasePatron(ctx context.Context, params oas.ErasePatronParams) (oas.ErasePatronRes, error) {
	if err := h.cmdBus.Dispatch(ctx, &patronscommandsv1.ErasePatron{PatronId: params.PatronId}); err != nil {
		code, msg := mapError(err)
		if code == http.StatusInternalServerError {
			return h.NewError(ctx, err), nil
		}
		return &oas.ErrorResponseStatusCode{StatusCode: code, Response: oas.ErrorResponse{Error: msg}}, nil
	}
	return &oas.ErasePatronNoContent{}, nil
}

func (h *Handler) LiftPatronSuspension(ctx context.Context, req *oas.LiftPatronSuspensionRequest, params oas.LiftPatronSuspensionParams) (oas.LiftPatronSuspensionRes, error) {
	if roleFromContext(ctx) != RoleManager {
		return &oas.ErrorResponseStatusCode{StatusCode: http.StatusForbidden, Response: oas.ErrorResponse{Error: "forbidden"}}, nil
	}
	if err := h.cmdBus.Dispatch(ctx, &patronscommandsv1.LiftPatronSuspension{
		PatronId: params.PatronId,
		LiftedBy: RoleManager,
		Reason:   req.Reason,
	}); err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[*patronsqueriesv1.PatronView](ctx, h.qryBus, &patronsqueriesv1.GetPatron{PatronId: params.PatronId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}
