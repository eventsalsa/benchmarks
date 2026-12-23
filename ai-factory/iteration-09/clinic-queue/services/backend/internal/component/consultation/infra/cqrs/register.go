package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption/kek"

	conspersistence "clinicqueue.dev/backend/internal/component/consultation/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/consultation/public/commands/v1"
)

func RegisterHandlers(bus *command.Bus, bundle *conspersistence.Bundle, keyCache *kek.CachingKeyring) error {
	registrations := []error{
		command.Register[publiccommands.RegisterConsultationPatient](bus, NewRegisterConsultationPatientHandler(bundle)),
		command.Register[publiccommands.EraseConsultationPatient](bus, NewEraseConsultationPatientHandler(bundle, keyCache)),
		command.Register[publiccommands.RecordConsultation](bus, NewRecordConsultationHandler(bundle)),
		command.Register[publiccommands.ScheduleFollowUp](bus, NewScheduleFollowUpHandler(bundle)),
	}
	for _, err := range registrations {
		if err != nil {
			return err
		}
	}
	return nil
}
