package cqrs

import (
	"context"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
	commandsv2 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v2"
)

// NewCompleteConsultationHandler constructs the CompleteConsultation handler.
func NewCompleteConsultationHandler(adapter persistence.Adapter[domain.Consultation, any]) (command.Handler[*commandsv1.CompleteConsultation], error) {
	h, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *commandsv1.CompleteConsultation) string { return cmd.GetConsultationId() },
		func(s domain.Consultation, cmd *commandsv1.CompleteConsultation) ([]any, error) {
			completedAt := time.Now().UTC()
			if cmd.GetCompletedAt() != nil {
				completedAt = cmd.GetCompletedAt().AsTime().UTC()
			}
			return domain.DecideCompleteConsultation(s, domain.CompleteConsultation{
				ConsultationID: cmd.GetConsultationId(),
				OutcomeCode:    cmd.OutcomeCode,
				CompletedAt:    completedAt,
			})
		},
	)
	if err != nil {
		return nil, err
	}
	return handlerFunc[*commandsv1.CompleteConsultation](func(ctx context.Context, cmd *commandsv1.CompleteConsultation) error {
		if cmd == nil {
			return domain.ErrConsultationNotFound
		}
		if _, err := uuid.Parse(cmd.GetConsultationId()); err != nil {
			return domain.ErrConsultationNotFound
		}
		return h.Handle(ctx, cmd)
	}), nil
}

// NewCompleteConsultationV2Handler constructs the v2 CompleteConsultation handler supporting referral tracking.
func NewCompleteConsultationV2Handler(adapter persistence.Adapter[domain.Consultation, any]) (command.Handler[*commandsv2.CompleteConsultation], error) {
	h, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *commandsv2.CompleteConsultation) string { return cmd.GetConsultationId() },
		func(s domain.Consultation, cmd *commandsv2.CompleteConsultation) ([]any, error) {
			completedAt := time.Now().UTC()
			if cmd.GetCompletedAt() != nil {
				completedAt = cmd.GetCompletedAt().AsTime().UTC()
			}
			return domain.DecideCompleteConsultation(s, domain.CompleteConsultation{
				ConsultationID:    cmd.GetConsultationId(),
				OutcomeCode:       cmd.OutcomeCode,
				ReferralSpecialty: cmd.ReferralSpecialty,
				ReferralNotes:     cmd.ReferralNotes,
				CompletedAt:       completedAt,
			})
		},
	)
	if err != nil {
		return nil, err
	}
	return handlerFunc[*commandsv2.CompleteConsultation](func(ctx context.Context, cmd *commandsv2.CompleteConsultation) error {
		if cmd == nil {
			return domain.ErrConsultationNotFound
		}
		if _, err := uuid.Parse(cmd.GetConsultationId()); err != nil {
			return domain.ErrConsultationNotFound
		}
		return h.Handle(ctx, cmd)
	}), nil
}
