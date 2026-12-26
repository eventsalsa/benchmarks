package rest

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/query"

	receptionCommands "github.com/clinic-queue/backend/internal/component/reception/public/commands"
	receptionQueries "github.com/clinic-queue/backend/internal/component/reception/public/queries"
	"github.com/clinic-queue/backend/internal/delivery/http/rest/gen"
)

func (h *Handler) ScheduleFollowUp(ctx context.Context, req *gen.ScheduleFollowUpRequest) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.ScheduleFollowUpV1{
		FollowUpID:   req.FollowUpID,
		PatientID:    req.PatientID,
		ScheduledFor: req.ScheduledFor,
		Reason:       req.Reason,
		CreatedAt:    time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: req.FollowUpID}, nil
}

func (h *Handler) ListFollowUps(ctx context.Context, params gen.ListFollowUpsParams) ([]gen.FollowUpResponse, error) {
	var q receptionQueries.ListFollowUpsV1
	if v, ok := params.PatientID.Get(); ok {
		q.PatientID = &v
	}
	items, err := query.Execute[[]receptionQueries.FollowUpDTO](ctx, h.queryBus, q)
	if err != nil {
		return nil, err
	}
	out := make([]gen.FollowUpResponse, len(items))
	for i, dto := range items {
		out[i] = toFollowUpResponse(dto)
	}
	return out, nil
}

func (h *Handler) GetFollowUp(ctx context.Context, params gen.GetFollowUpParams) (*gen.FollowUpResponse, error) {
	dto, err := query.Execute[receptionQueries.FollowUpDTO](ctx, h.queryBus, receptionQueries.GetFollowUpV1{
		FollowUpID: params.FollowUpId,
	})
	if err != nil {
		return nil, err
	}
	resp := toFollowUpResponse(dto)
	return &resp, nil
}

func (h *Handler) CancelFollowUp(ctx context.Context, req *gen.CancelFollowUpRequest, params gen.CancelFollowUpParams) (*gen.AcceptedIdResponse, error) {
	err := h.cmdBus.Dispatch(ctx, receptionCommands.CancelFollowUpV1{
		FollowUpID:  params.FollowUpId,
		Reason:      req.Reason,
		CancelledAt: time.Now().UTC(),
	})
	if err != nil {
		return nil, err
	}
	return &gen.AcceptedIdResponse{ID: params.FollowUpId}, nil
}

func toFollowUpResponse(dto receptionQueries.FollowUpDTO) gen.FollowUpResponse {
	return gen.FollowUpResponse{
		FollowUpID:   dto.FollowUpID,
		PatientID:    dto.PatientID,
		ScheduledFor: dto.ScheduledFor,
		Reason:       dto.Reason,
		Status:       dto.Status,
		CancelReason: gen.NewOptString(dto.CancelReason),
		CreatedAt:    dto.CreatedAt,
		CancelledAt:  optNilDateTime(dto.CancelledAt),
	}
}
