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

func toPatronResponse(v queries.PatronView) *ogenapi.PatronResponse {
	resp := &ogenapi.PatronResponse{
		PatronID:         v.PatronID,
		FullName:         v.FullName,
		Email:            v.Email,
		Phone:            v.Phone,
		Status:           v.Status,
		SuspensionReason: v.SuspensionReason,
		RegisteredAt:     v.RegisteredAt.UTC(),
		UpdatedAt:        v.UpdatedAt.UTC(),
	}
	if v.SuspendedAt != nil {
		resp.SuspendedAt = ogenapi.NewOptNilDateTime(v.SuspendedAt.UTC())
	}
	if v.SuspensionLiftedAt != nil {
		resp.SuspensionLiftedAt = ogenapi.NewOptNilDateTime(v.SuspensionLiftedAt.UTC())
	}
	if v.ErasedAt != nil {
		resp.ErasedAt = ogenapi.NewOptNilDateTime(v.ErasedAt.UTC())
	}
	return resp
}

func (h *Handler) RegisterPatron(ctx context.Context, req *ogenapi.RegisterPatronRequest) (ogenapi.RegisterPatronRes, error) {
	patronID := strings.TrimSpace(req.PatronID)
	if hasNul(patronID, req.FullName, req.Email, req.Phone) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	err := h.cmdBus.Dispatch(ctx, commands.RegisterPatronV1{
		PatronID:     patronID,
		FullName:     req.FullName,
		Email:        req.Email,
		Phone:        req.Phone,
		RegisteredAt: time.Now().UTC(),
	})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[queries.PatronView](ctx, h.queryBus, queries.GetPatronV1{PatronID: patronID})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}

func (h *Handler) GetPatron(ctx context.Context, params ogenapi.GetPatronParams) (ogenapi.GetPatronRes, error) {
	if hasNul(params.PatronId) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	view, err := query.Execute[queries.PatronView](ctx, h.queryBus, queries.GetPatronV1{PatronID: params.PatronId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}

func (h *Handler) GetPatronByEmail(ctx context.Context, params ogenapi.GetPatronByEmailParams) (ogenapi.GetPatronByEmailRes, error) {
	if hasNul(params.Email) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	view, err := query.Execute[queries.PatronView](ctx, h.queryBus, queries.GetPatronByEmailV1{Email: params.Email})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}

func (h *Handler) UpdatePatronContact(ctx context.Context, req *ogenapi.UpdatePatronContactRequest, params ogenapi.UpdatePatronContactParams) (ogenapi.UpdatePatronContactRes, error) {
	if hasNul(params.PatronId, req.Email, req.Phone) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	err := h.cmdBus.Dispatch(ctx, commands.UpdatePatronContactV1{
		PatronID:  params.PatronId,
		Email:     req.Email,
		Phone:     req.Phone,
		UpdatedAt: time.Now().UTC(),
	})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[queries.PatronView](ctx, h.queryBus, queries.GetPatronV1{PatronID: params.PatronId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}

func (h *Handler) ErasePatron(ctx context.Context, params ogenapi.ErasePatronParams) (ogenapi.ErasePatronRes, error) {
	if hasNul(params.PatronId) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	err := h.cmdBus.Dispatch(ctx, commands.ErasePatronV1{
		PatronID: params.PatronId,
		ErasedAt: time.Now().UTC(),
	})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return &ogenapi.StatusResponse{Status: "erased"}, nil
}

func (h *Handler) LiftPatronSuspension(ctx context.Context, params ogenapi.LiftPatronSuspensionParams) (ogenapi.LiftPatronSuspensionRes, error) {
	if hasNul(params.PatronId) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	err := h.cmdBus.Dispatch(ctx, commands.LiftPatronSuspensionV1{
		PatronID: params.PatronId,
		LiftedAt: time.Now().UTC(),
	})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[queries.PatronView](ctx, h.queryBus, queries.GetPatronV1{PatronID: params.PatronId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toPatronResponse(view), nil
}
