package cqrs

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
)

// NewCancelQueueEntryHandler constructs the CancelQueueEntry handler backed by SnapshotAdapter.
func NewCancelQueueEntryHandler(adapter persistence.Adapter[domain.ClinicQueue, any]) (command.Handler[*commandsv1.CancelQueueEntry], error) {
	return persistence.NewCommandHandler(
		adapter,
		func(cmd *commandsv1.CancelQueueEntry) string { return queueIDOrDefault(cmd.GetQueueId()) },
		func(s domain.ClinicQueue, cmd *commandsv1.CancelQueueEntry) ([]any, error) {
			cancelledAt := time.Now().UTC()
			if cmd.GetCancelledAt() != nil {
				cancelledAt = cmd.GetCancelledAt().AsTime().UTC()
			}
			return domain.DecideCancelQueueEntry(s, domain.CancelQueueEntry{
				QueueID:     queueIDOrDefault(cmd.GetQueueId()),
				EntryID:     cmd.GetEntryId(),
				Reason:      cmd.GetReason(),
				CancelledAt: cancelledAt,
			})
		},
	)
}
