package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/payouts/domain"
	"treasury-ledger/backend/internal/component/payouts/public/commands"
)

func registerQueuePayout(bus *command.Bus, adapter cqrsper.Adapter[domain.Payout, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.QueuePayout) string { return targetID(cmd.PayoutID) },
		domain.DecideQueuePayout,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.QueuePayout](func(ctx context.Context, cmd commands.QueuePayout) error {
		return domainHandler.Handle(ctx, domain.QueuePayout{
			PayoutID:    cmd.PayoutID,
			ExpenseID:   cmd.ExpenseID,
			RecipientID: cmd.RecipientID,
			AmountCents: cmd.AmountCents,
			Currency:    cmd.Currency,
			CostCenter:  cmd.CostCenter,
			QueuedAt:    cmd.QueuedAt,
		})
	})
	return command.Register(bus, publicHandler)
}
