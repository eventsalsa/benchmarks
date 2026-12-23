package consultation

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/query"
	"github.com/google/uuid"

	publiccommands "clinicqueue.dev/backend/internal/component/consultation/public/commands/v1"
	publicqueries "clinicqueue.dev/backend/internal/component/consultation/public/queries/v1"
	ogen "clinicqueue.dev/backend/internal/delivery/http/consultation/ogen"
)

func (h *Handler) ScheduleFollowUp(ctx context.Context, req *ogen.ScheduleFollowUpRequest) (ogen.ScheduleFollowUpRes, error) {
	followUpID := strings.TrimSpace(req.FollowUpId.Or(""))
	if followUpID == "" {
		followUpID = uuid.NewString()
	}
	err := h.commands.Dispatch(ctx, publiccommands.ScheduleFollowUp{
		FollowUpID:   followUpID,
		PatientID:    req.PatientId,
		ClinicianID:  req.ClinicianId,
		ScheduledFor: req.ScheduledFor,
		ScheduledAt:  h.now(),
	})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	view, err := query.Execute[publicqueries.FollowUpView](ctx, h.queries, publicqueries.GetFollowUp{FollowUpID: followUpID})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return followUpResponse(view), nil
}

func (h *Handler) GetFollowUp(ctx context.Context, params ogen.GetFollowUpParams) (ogen.GetFollowUpRes, error) {
	view, err := query.Execute[publicqueries.FollowUpView](ctx, h.queries, publicqueries.GetFollowUp{FollowUpID: params.FollowUpId})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	return followUpResponse(view), nil
}

func (h *Handler) ListPatientFollowUps(ctx context.Context, params ogen.ListPatientFollowUpsParams) (ogen.ListPatientFollowUpsRes, error) {
	items, err := query.Execute[[]publicqueries.FollowUpView](ctx, h.queries, publicqueries.ListPatientFollowUps{PatientID: params.PatientId})
	if err != nil {
		if resp := mapError(err); resp != nil {
			return resp, nil
		}
		return nil, err
	}
	followUps := make([]ogen.FollowUpResponse, 0, len(items))
	for _, item := range items {
		followUps = append(followUps, *followUpResponse(item))
	}
	return &ogen.FollowUpListResponse{FollowUps: followUps}, nil
}

func followUpResponse(view publicqueries.FollowUpView) *ogen.FollowUpResponse {
	return &ogen.FollowUpResponse{
		FollowUpId:   view.FollowUpID,
		PatientId:    view.PatientID,
		ClinicianId:  view.ClinicianID,
		ScheduledFor: view.ScheduledFor,
		ScheduledAt:  view.ScheduledAt,
	}
}
