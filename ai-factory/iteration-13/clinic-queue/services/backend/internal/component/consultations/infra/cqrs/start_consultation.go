package cqrs

import (
	"context"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/consultations/public/commands/v1"
)

// NewStartConsultationHandler constructs the StartConsultation handler.
func NewStartConsultationHandler(adapter persistence.Adapter[domain.Consultation, any]) (command.Handler[*commandsv1.StartConsultation], error) {
	h, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *commandsv1.StartConsultation) string { return cmd.GetConsultationId() },
		func(s domain.Consultation, cmd *commandsv1.StartConsultation) ([]any, error) {
			startedAt := time.Now().UTC()
			if cmd.GetStartedAt() != nil {
				startedAt = cmd.GetStartedAt().AsTime().UTC()
			}
			return domain.DecideStartConsultation(s, domain.StartConsultation{
				ConsultationID: cmd.GetConsultationId(),
				ClinicianID:    cmd.GetClinicianId(),
				StartedAt:      startedAt,
			})
		},
	)
	if err != nil {
		return nil, err
	}
	return handlerFunc[*commandsv1.StartConsultation](func(ctx context.Context, cmd *commandsv1.StartConsultation) error {
		if cmd == nil {
			return domain.ErrConsultationNotFound
		}
		if _, err := uuid.Parse(cmd.GetConsultationId()); err != nil {
			return domain.ErrConsultationNotFound
		}
		return h.Handle(ctx, cmd)
	}), nil
}
