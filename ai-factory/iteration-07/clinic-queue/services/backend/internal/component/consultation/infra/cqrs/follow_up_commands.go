package cqrs

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain"
	v1 "github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/domain/events/v1"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/infra/persistence"
	"github.com/eventsalsa/benchmarks/clinic-queue/services/backend/internal/component/consultation/public"
)

func (h *CommandHandlers) handleScheduleFollowUp(ctx context.Context, cmd *public.ScheduleFollowUp) error {
	followUpID := strings.TrimSpace(cmd.GetFollowUpId())
	patientID := strings.TrimSpace(cmd.GetPatientId())
	err := h.followUps.Write(ctx, followUpID, func(state domain.FollowUp) ([]v1.Event, error) {
		return domain.DecideScheduleFollowUp(state, domain.ScheduleFollowUp{
			FollowUpID:     cmd.GetFollowUpId(),
			ConsultationID: cmd.GetConsultationId(),
			PatientID:      cmd.GetPatientId(),
			ScheduledFor:   public.TimestampToTime(cmd.GetScheduledFor()),
			Instructions:   cmd.GetInstructions(),
			ScheduledAt:    public.TimestampToTime(cmd.GetScheduledAt()),
		})
	}, persistence.WriteHooks[domain.FollowUp, v1.Event]{
		BeforeDecide: func(txCtx context.Context, tx pgx.Tx, _ string, _ domain.FollowUp) error {
			if patientID == "" {
				return nil
			}
			return checkActivePatientKey(txCtx, tx, h.keyStore, patientID)
		},
	})
	return translateError(err)
}

func (h *CommandHandlers) handleCancelFollowUp(ctx context.Context, cmd *public.CancelFollowUp) error {
	followUpID := strings.TrimSpace(cmd.GetFollowUpId())
	err := h.followUps.Write(ctx, followUpID, func(state domain.FollowUp) ([]v1.Event, error) {
		return domain.DecideCancelFollowUp(state, domain.CancelFollowUp{
			FollowUpID:  cmd.GetFollowUpId(),
			ReasonCode:  cmd.GetReasonCode(),
			CancelledAt: public.TimestampToTime(cmd.GetCancelledAt()),
		})
	}, persistence.WriteHooks[domain.FollowUp, v1.Event]{})
	return translateError(err)
}
