package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
)

// NewOpenConsultationHandler constructs the policy-only OpenConsultation handler.
func NewOpenConsultationHandler(adapter persistence.Adapter[domain.Consultation, any]) (command.Handler[domain.OpenConsultation], error) {
	return persistence.NewCommandHandler(
		adapter,
		func(cmd domain.OpenConsultation) string { return cmd.ConsultationID },
		domain.DecideOpenConsultation,
	)
}
