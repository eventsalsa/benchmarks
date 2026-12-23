package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/encryption/kek"

	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
)

func RegisterHandlers(bus *command.Bus, bundle *recpersistence.Bundle, keyCache *kek.CachingKeyring) error {
	registrations := []error{
		command.Register[publiccommands.RegisterPatient](bus, NewRegisterPatientHandler(bundle)),
		command.Register[publiccommands.ErasePatient](bus, NewErasePatientHandler(bundle, keyCache)),
		command.Register[publiccommands.CheckInPatient](bus, NewCheckInPatientHandler(bundle)),
		command.Register[publiccommands.CallPatient](bus, NewCallPatientHandler(bundle)),
		command.Register[publiccommands.CancelQueueEntry](bus, NewCancelQueueEntryHandler(bundle)),
		command.Register[publiccommands.MarkQueueEntryNoShow](bus, NewMarkQueueEntryNoShowHandler(bundle)),
		command.Register[publiccommands.IssueKioskCredential](bus, NewIssueKioskCredentialHandler(bundle)),
		command.Register[publiccommands.RotateKioskCredential](bus, NewRotateKioskCredentialHandler(bundle)),
	}
	for _, err := range registrations {
		if err != nil {
			return err
		}
	}
	return nil
}
