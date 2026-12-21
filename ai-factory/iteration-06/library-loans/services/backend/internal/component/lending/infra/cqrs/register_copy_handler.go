package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

func NewRegisterCopyHandler(
	adapter cqrspersistence.Adapter[domain.Copy, domain.Event],
) (command.Handler[commands.RegisterCopy], error) {
	handler, err := cqrspersistence.NewCommandHandler[domain.Copy, domain.Event, commands.RegisterCopy](
		adapter,
		func(cmd commands.RegisterCopy) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.RegisterCopy) ([]domain.Event, error) {
			return domain.DecideRegisterCopy(state, toDomainRegisterCopy(cmd))
		},
	)
	if err != nil {
		return nil, err
	}
	return command.Func[commands.RegisterCopy](func(ctx context.Context, cmd commands.RegisterCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			_, decideErr := domain.DecideRegisterCopy(domain.Decider{}.Initial(""), toDomainRegisterCopy(cmd))
			return decideErr
		}
		return handler.Handle(ctx, cmd)
	}), nil
}

func toDomainRegisterCopy(cmd commands.RegisterCopy) domain.RegisterCopy {
	return domain.RegisterCopy{
		CopyID:       cmd.CopyID,
		Title:        cmd.Title,
		ISBN:         cmd.ISBN,
		RegisteredAt: cmd.RegisteredAt,
	}
}
