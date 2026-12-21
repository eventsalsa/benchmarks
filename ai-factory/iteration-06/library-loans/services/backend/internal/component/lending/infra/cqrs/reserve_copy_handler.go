package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

func NewReserveCopyHandler(
	adapter cqrspersistence.Adapter[domain.Copy, domain.Event],
) (command.Handler[commands.ReserveCopy], error) {
	handler, err := cqrspersistence.NewCommandHandler[domain.Copy, domain.Event, commands.ReserveCopy](
		adapter,
		func(cmd commands.ReserveCopy) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.ReserveCopy) ([]domain.Event, error) {
			return domain.DecideReserveCopy(state, toDomainReserveCopy(cmd))
		},
	)
	if err != nil {
		return nil, err
	}
	return command.Func[commands.ReserveCopy](func(ctx context.Context, cmd commands.ReserveCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			_, decideErr := domain.DecideReserveCopy(domain.Decider{}.Initial(""), toDomainReserveCopy(cmd))
			return decideErr
		}
		return handler.Handle(ctx, cmd)
	}), nil
}

func toDomainReserveCopy(cmd commands.ReserveCopy) domain.ReserveCopy {
	return domain.ReserveCopy{
		CopyID:        cmd.CopyID,
		ReservationID: cmd.ReservationID,
		PatronID:      cmd.PatronID,
		ReservedAt:    cmd.ReservedAt,
	}
}
