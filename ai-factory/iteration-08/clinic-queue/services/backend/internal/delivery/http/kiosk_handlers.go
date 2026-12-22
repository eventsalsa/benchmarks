package http

import (
	"context"

	receptioncommands "clinic-queue/backend/internal/component/reception/public/commands"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

// IssueKioskToken dispatches IssueKioskToken to the command bus.
func (h *Handler) IssueKioskToken(
	ctx context.Context,
	req *ogenapi.KioskTokenRequest,
	params ogenapi.IssueKioskTokenParams,
) (ogenapi.IssueKioskTokenRes, error) {
	cmd := receptioncommands.IssueKioskToken{
		KioskID:  params.KioskId,
		Token:    req.Token,
		IssuedAt: h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.IssueKioskTokenNoContent{}, nil
}

// RotateKioskToken dispatches RotateKioskToken to the command bus.
func (h *Handler) RotateKioskToken(
	ctx context.Context,
	req *ogenapi.KioskTokenRequest,
	params ogenapi.RotateKioskTokenParams,
) (ogenapi.RotateKioskTokenRes, error) {
	cmd := receptioncommands.RotateKioskToken{
		KioskID:   params.KioskId,
		Token:     req.Token,
		RotatedAt: h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.RotateKioskTokenNoContent{}, nil
}

// PurgeKioskToken dispatches PurgeKioskToken to the command bus.
func (h *Handler) PurgeKioskToken(
	ctx context.Context,
	params ogenapi.PurgeKioskTokenParams,
) (ogenapi.PurgeKioskTokenRes, error) {
	cmd := receptioncommands.PurgeKioskToken{KioskID: params.KioskId, PurgedAt: h.clock().UTC()}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.PurgeKioskTokenNoContent{}, nil
}
