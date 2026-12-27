package cqrs

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	recpersistence "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	commandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
)

// NewCallNextPatientHandler constructs the CallNextPatient handler backed by SnapshotAdapter.
func NewCallNextPatientHandler(adapter persistence.Adapter[domain.ClinicQueue, any]) (command.Handler[*commandsv1.CallNextPatient], error) {
	return persistence.NewCommandHandler(
		adapter,
		func(cmd *commandsv1.CallNextPatient) string { return queueIDOrDefault(cmd.GetQueueId()) },
		func(s domain.ClinicQueue, cmd *commandsv1.CallNextPatient) ([]any, error) {
			calledAt := time.Now().UTC()
			if cmd.GetCalledAt() != nil {
				calledAt = cmd.GetCalledAt().AsTime().UTC()
			}
			return domain.DecideCallNextPatient(s, domain.CallNextPatient{
				QueueID:  queueIDOrDefault(cmd.GetQueueId()),
				RoomCode: cmd.GetRoomCode(),
				CalledAt: calledAt,
			})
		},
	)
}

func queueIDOrDefault(id string) string {
	if id == "" {
		return recpersistence.DefaultQueueID
	}
	return id
}
