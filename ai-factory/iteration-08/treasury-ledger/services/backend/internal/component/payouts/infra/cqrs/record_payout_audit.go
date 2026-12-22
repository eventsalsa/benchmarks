package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	cqrsper "eventsalsa.dev/cqrs/persistence"

	"treasury-ledger/backend/internal/component/payouts/domain"
	"treasury-ledger/backend/internal/component/payouts/public/commands"
)

func registerRecordPayoutAudit(bus *command.Bus, adapter cqrsper.Adapter[domain.PayoutAudit, any]) error {
	domainHandler := cqrsper.MustNewCommandHandler(adapter,
		func(cmd domain.RecordPayoutAudit) string { return targetID(cmd.AuditID) },
		domain.DecideRecordPayoutAudit,
	)
	if err := command.Register(bus, domainHandler); err != nil {
		return err
	}
	publicHandler := command.Func[commands.RecordPayoutAudit](func(ctx context.Context, cmd commands.RecordPayoutAudit) error {
		return domainHandler.Handle(ctx, domain.RecordPayoutAudit{
			AuditID:     cmd.AuditID,
			PayoutID:    cmd.PayoutID,
			ExpenseID:   cmd.ExpenseID,
			AmountCents: cmd.AmountCents,
			RecordedAt:  cmd.RecordedAt,
		})
	})
	return command.Register(bus, publicHandler)
}
