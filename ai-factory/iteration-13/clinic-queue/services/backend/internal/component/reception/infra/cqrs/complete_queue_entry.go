package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
)

// NewCompleteQueueEntryHandler constructs the policy-only CompleteQueueEntry handler.
func NewCompleteQueueEntryHandler(adapter persistence.Adapter[domain.ClinicQueue, any]) (command.Handler[domain.CompleteQueueEntry], error) {
	return persistence.NewCommandHandler(
		adapter,
		func(cmd domain.CompleteQueueEntry) string { return queueIDOrDefault(cmd.QueueID) },
		domain.DecideCompleteQueueEntry,
	)
}
