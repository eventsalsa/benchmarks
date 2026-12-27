package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/consultations/domain"
)

// NewAbortConsultationHandler constructs the policy-only AbortConsultation handler.
func NewAbortConsultationHandler(adapter persistence.Adapter[domain.Consultation, any]) (command.Handler[domain.AbortConsultation], error) {
	return persistence.NewCommandHandler(
		adapter,
		func(cmd domain.AbortConsultation) string { return cmd.ConsultationID },
		domain.DecideAbortConsultation,
	)
}
