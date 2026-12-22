package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/expenses/domain"
	"treasury-ledger/backend/internal/component/expenses/public/commands"
)

func registerAttachReceipt(bus *command.Bus, adapter cqrsper.Adapter[domain.Expense, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.AttachReceipt) string { return targetID(cmd.ExpenseID) },
		domain.DecideAttachReceipt,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.AttachReceipt](func(ctx context.Context, cmd commands.AttachReceipt) error {
		return domainHandler.Handle(ctx, domain.AttachReceipt{
			ExpenseID:  cmd.ExpenseID,
			ReceiptID:  cmd.ReceiptID,
			StorageURI: cmd.StorageURI,
			AttachedAt: cmd.AttachedAt,
		})
	})
	return command.Register(bus, publicHandler)
}
