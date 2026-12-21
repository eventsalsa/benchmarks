package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

func NewReturnCopyHandler(
	adapter cqrspersistence.Adapter[domain.Copy, domain.Event],
) (command.Handler[commands.ReturnCopy], error) {
	handler, err := cqrspersistence.NewCommandHandler[domain.Copy, domain.Event, commands.ReturnCopy](
		adapter,
		func(cmd commands.ReturnCopy) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.ReturnCopy) ([]domain.Event, error) {
			return domain.DecideReturnCopy(state, toDomainReturnCopy(cmd))
		},
	)
	if err != nil {
		return nil, err
	}
	return command.Func[commands.ReturnCopy](func(ctx context.Context, cmd commands.ReturnCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			_, decideErr := domain.DecideReturnCopy(domain.Decider{}.Initial(""), toDomainReturnCopy(cmd))
			return decideErr
		}
		return handler.Handle(ctx, cmd)
	}), nil
}

func toDomainReturnCopy(cmd commands.ReturnCopy) domain.ReturnCopy {
	return domain.ReturnCopy{
		CopyID:     cmd.CopyID,
		LoanID:     cmd.LoanID,
		ReturnedAt: cmd.ReturnedAt,
	}
}
