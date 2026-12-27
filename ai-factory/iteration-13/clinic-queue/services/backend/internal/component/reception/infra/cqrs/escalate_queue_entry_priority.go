package cqrs

import (
	"context"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	commandsv2 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v2"
)

// NewEscalateQueueEntryPriorityHandler constructs the EscalateQueueEntryPriority handler backed by SnapshotAdapter.
func NewEscalateQueueEntryPriorityHandler(adapter persistence.Adapter[domain.ClinicQueue, any]) (command.Handler[*commandsv2.EscalateQueueEntryPriority], error) {
	h, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *commandsv2.EscalateQueueEntryPriority) string { return queueIDOrDefault(cmd.GetQueueId()) },
		func(s domain.ClinicQueue, cmd *commandsv2.EscalateQueueEntryPriority) ([]any, error) {
			escalatedAt := time.Now().UTC()
			if cmd.GetEscalatedAt() != nil {
				escalatedAt = cmd.GetEscalatedAt().AsTime().UTC()
			}
			return domain.DecideEscalateQueueEntryPriority(s, domain.EscalateQueueEntryPriority{
				QueueID:     queueIDOrDefault(cmd.GetQueueId()),
				EntryID:     cmd.GetEntryId(),
				NewPriority: cmd.GetNewPriority(),
				Reason:      cmd.GetReason(),
				EscalatedAt: escalatedAt,
			})
		},
	)
	if err != nil {
		return nil, err
	}
	return handlerFunc[*commandsv2.EscalateQueueEntryPriority](func(ctx context.Context, cmd *commandsv2.EscalateQueueEntryPriority) error {
		if cmd == nil {
			return domain.ErrEntryNotFound
		}
		if _, err := uuid.Parse(cmd.GetEntryId()); err != nil {
			return domain.ErrEntryNotFound
		}
		return h.Handle(ctx, cmd)
	}), nil
}
