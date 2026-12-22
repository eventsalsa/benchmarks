package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
)

// NewReserveCopyHandler adapts the public ReserveCopy command to the Copy aggregate.
func NewReserveCopyHandler(writer *persistence.CopyWriter) (command.Handler[commands.ReserveCopy], error) {
	return cqrspersistence.NewCommandHandler[domain.Copy, domain.CopyEvent, commands.ReserveCopy](
		writer.Adapter(),
		func(cmd commands.ReserveCopy) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.ReserveCopy) ([]domain.CopyEvent, error) {
			return domain.DecideReserveCopy(state, domain.ReserveCopy{
				CopyID:        cmd.CopyID,
				ReservationID: cmd.ReservationID,
				PatronID:      cmd.PatronID,
				ReservedAt:    cmd.ReservedAt,
			})
		},
	)
}
