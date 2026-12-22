package http

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	consultationcommands "clinic-queue/backend/internal/component/consultation/public/commands"
	consultationqueries "clinic-queue/backend/internal/component/consultation/public/queries"
	"clinic-queue/backend/internal/delivery/http/ogenapi"
)

// ScheduleFollowUp dispatches ScheduleFollowUp to the command bus.
func (h *Handler) ScheduleFollowUp(
	ctx context.Context,
	req *ogenapi.ScheduleFollowUpRequest,
) (ogenapi.ScheduleFollowUpRes, error) {
	cmd := consultationcommands.ScheduleFollowUp{
		FollowUpID:     req.FollowUpID,
		PatientID:      req.PatientID,
		ConsultationID: req.ConsultationID,
		Reason:         req.Reason,
		ScheduledFor:   req.ScheduledFor.UTC(),
		ScheduledAt:    h.clock().UTC(),
	}
	if err := h.commands.Dispatch(ctx, cmd); err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.ScheduleFollowUpCreated{}, nil
}

// GetFollowUp executes the follow-up summary query.
func (h *Handler) GetFollowUp(
	ctx context.Context,
	params ogenapi.GetFollowUpParams,
) (ogenapi.GetFollowUpRes, error) {
	followUp, err := query.Execute[consultationqueries.FollowUp](
		ctx,
		h.queries,
		consultationqueries.GetFollowUp{FollowUpID: params.FollowUpId},
	)
	if err != nil {
		return nil, mapDomainError(err)
	}
	return &ogenapi.FollowUp{
		FollowUpID:     followUp.FollowUpID,
		PatientID:      followUp.PatientID,
		ConsultationID: followUp.ConsultationID,
		Reason:         followUp.Reason,
		ScheduledFor:   followUp.ScheduledFor,
		ScheduledAt:    followUp.ScheduledAt,
		Status:         followUp.Status,
	}, nil
}
