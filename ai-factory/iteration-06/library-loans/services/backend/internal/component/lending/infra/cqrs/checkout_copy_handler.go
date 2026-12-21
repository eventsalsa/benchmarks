package cqrs

import (
	"context"
	"strings"

	"eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/commands/v1"
)

func NewCheckoutCopyHandler(
	adapter cqrspersistence.Adapter[domain.Copy, domain.Event],
) (command.Handler[commands.CheckoutCopy], error) {
	handler, err := cqrspersistence.NewCommandHandler[domain.Copy, domain.Event, commands.CheckoutCopy](
		adapter,
		func(cmd commands.CheckoutCopy) string { return cmd.CopyID },
		func(state domain.Copy, cmd commands.CheckoutCopy) ([]domain.Event, error) {
			return domain.DecideCheckoutCopy(state, toDomainCheckoutCopy(cmd))
		},
	)
	if err != nil {
		return nil, err
	}
	return command.Func[commands.CheckoutCopy](func(ctx context.Context, cmd commands.CheckoutCopy) error {
		if strings.TrimSpace(cmd.CopyID) == "" {
			_, decideErr := domain.DecideCheckoutCopy(domain.Decider{}.Initial(""), toDomainCheckoutCopy(cmd))
			return decideErr
		}
		return handler.Handle(ctx, cmd)
	}), nil
}

func toDomainCheckoutCopy(cmd commands.CheckoutCopy) domain.CheckoutCopy {
	return domain.CheckoutCopy{
		CopyID:       cmd.CopyID,
		LoanID:       cmd.LoanID,
		PatronID:     cmd.PatronID,
		CheckedOutAt: cmd.CheckedOutAt,
		DueAt:        cmd.DueAt,
	}
}
