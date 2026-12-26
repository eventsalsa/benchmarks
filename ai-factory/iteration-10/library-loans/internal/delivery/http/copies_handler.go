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

func toCopyResponse(v queries.CopyView) *ogenapi.CopyResponse {
	return &ogenapi.CopyResponse{
		CopyID:           v.CopyID,
		Isbn:             v.ISBN,
		Title:            v.Title,
		Author:           v.Author,
		Status:           v.Status,
		ActiveLoanID:     v.ActiveLoanID,
		QuarantineReason: v.QuarantineReason,
		RegisteredAt:     v.RegisteredAt.UTC(),
		UpdatedAt:        v.UpdatedAt.UTC(),
	}
}

func (h *Handler) RegisterCopy(ctx context.Context, req *ogenapi.RegisterCopyRequest) (ogenapi.RegisterCopyRes, error) {
	copyID := strings.TrimSpace(req.CopyID)
	if hasNul(copyID, req.Isbn, req.Title, req.Author) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	err := h.cmdBus.Dispatch(ctx, commands.RegisterCopyV1{
		CopyID:       copyID,
		ISBN:         req.Isbn,
		Title:        req.Title,
		Author:       req.Author,
		RegisteredAt: time.Now().UTC(),
	})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	view, err := query.Execute[queries.CopyView](ctx, h.queryBus, queries.GetCopyV1{CopyID: copyID})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toCopyResponse(view), nil
}

func (h *Handler) GetCopy(ctx context.Context, params ogenapi.GetCopyParams) (ogenapi.GetCopyRes, error) {
	if hasNul(params.CopyId) {
		return h.NewError(ctx, public.ErrInvalidInput), nil
	}
	view, err := query.Execute[queries.CopyView](ctx, h.queryBus, queries.GetCopyV1{CopyID: params.CopyId})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	return toCopyResponse(view), nil
}
