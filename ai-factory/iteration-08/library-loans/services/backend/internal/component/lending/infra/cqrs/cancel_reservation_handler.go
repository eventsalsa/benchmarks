package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/infra/persistence"
	"example.com/library-loans/services/backend/internal/component/lending/public/commands"
)

// NewCancelReservationHandler adapts the public CancelReservation command to the Copy aggregate.
func NewCancelReservationHandler(writer *persistence.CopyWriter) (command.Handler[commands.CancelReservation], error) {
	return cqrspersistence.NewCommandHandler[domain.Copy, domain.CopyEvent, commands.CancelReservation](
		writer.Adapter(),
		func(cmd commands.CancelReservation) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.CancelReservation) ([]domain.CopyEvent, error) {
			return domain.DecideCancelReservation(state, domain.CancelReservation{
				CopyID:        cmd.CopyID,
				ReservationID: cmd.ReservationID,
				PatronID:      cmd.PatronID,
				CancelledAt:   cmd.CancelledAt,
			})
		},
	)
}
