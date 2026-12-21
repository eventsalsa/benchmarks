package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

func NewCancelReservationHandler(
	adapter cqrspersistence.Adapter[domain.Copy, domain.Event],
) (command.Handler[commands.CancelReservation], error) {
	handler, err := cqrspersistence.NewCommandHandler[domain.Copy, domain.Event, commands.CancelReservation](
		adapter,
		func(cmd commands.CancelReservation) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.CancelReservation) ([]domain.Event, error) {
			return domain.DecideCancelReservation(state, toDomainCancelReservation(cmd))
		},
	)
	if err != nil {
		return nil, err
	}
	return command.Func[commands.CancelReservation](func(ctx context.Context, cmd commands.CancelReservation) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			_, decideErr := domain.DecideCancelReservation(domain.Decider{}.Initial(""), toDomainCancelReservation(cmd))
			return decideErr
		}
		return handler.Handle(ctx, cmd)
	}), nil
}

func toDomainCancelReservation(cmd commands.CancelReservation) domain.CancelReservation {
	return domain.CancelReservation{
		CopyID:        cmd.CopyID,
		ReservationID: cmd.ReservationID,
		PatronID:      cmd.PatronID,
		CancelledAt:   cmd.CancelledAt,
	}
}
