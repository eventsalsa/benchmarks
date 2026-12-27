package cqrs

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
)

// NewRecordNoShowHandler constructs the RecordNoShow handler backed by SnapshotAdapter.
func NewRecordNoShowHandler(adapter persistence.Adapter[domain.ClinicQueue, any]) (command.Handler[*commandsv1.RecordNoShow], error) {
	return persistence.NewCommandHandler(
		adapter,
		func(cmd *commandsv1.RecordNoShow) string { return queueIDOrDefault(cmd.GetQueueId()) },
		func(s domain.ClinicQueue, cmd *commandsv1.RecordNoShow) ([]any, error) {
			markedAt := time.Now().UTC()
			if cmd.GetMarkedAt() != nil {
				markedAt = cmd.GetMarkedAt().AsTime().UTC()
			}
			return domain.DecideRecordNoShow(s, domain.RecordNoShow{
				QueueID:  queueIDOrDefault(cmd.GetQueueId()),
				EntryID:  cmd.GetEntryId(),
				MarkedAt: markedAt,
			})
		},
	)
}
