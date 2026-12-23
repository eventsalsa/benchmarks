package cqrs

import (
	"strings"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
	publiccommands "clinicqueue.dev/backend/internal/component/reception/public/commands/v1"
)

func NewCallPatientHandler(bundle *recpersistence.Bundle) command.Handler[publiccommands.CallPatient] {
	inner := persistence.MustNewCommandHandler[domain.QueueEntryState, any, domain.CallPatient](
		queueEntryAdapter(bundle),
		func(c domain.CallPatient) string { return strings.TrimSpace(c.QueueEntryID) },
		domain.DecideCallPatient,
	)
	return &translatedHandler[publiccommands.CallPatient, domain.CallPatient]{
		toDomain: func(c publiccommands.CallPatient) domain.CallPatient {
			return domain.CallPatient{QueueEntryID: c.QueueEntryID, CalledAt: c.CalledAt, Priority: c.Priority}
		},
		inner: inner,
	}
}
