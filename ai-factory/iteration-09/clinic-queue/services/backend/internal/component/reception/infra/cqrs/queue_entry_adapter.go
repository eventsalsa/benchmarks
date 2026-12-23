package cqrs

import (
	"eventsalsa.dev/cqrs/persistence"

	domain "clinicqueue.dev/backend/internal/component/reception/domain"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
)

func queueEntryAdapter(bundle *recpersistence.Bundle) persistence.Adapter[domain.QueueEntryState, any] {
	return persistence.FromEventRepository[domain.QueueEntryState, any](bundle.QueueEntries, persistence.Decider[domain.QueueEntryState, any]{
		Initial: domain.InitialQueueEntryState,
		Evolve:  domain.EvolveQueueEntry,
	})
}
