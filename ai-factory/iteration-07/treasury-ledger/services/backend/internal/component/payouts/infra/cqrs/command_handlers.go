package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/domain"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/payouts/public/commands"
)

// RegisterCommandHandlers registers domain and public Payout command handlers.
func RegisterCommandHandlers(bus *command.Bus, adapter persistence.Adapter[domain.Payout, domain.Event]) {
	registerQueuePayout(bus, adapter)
	registerRecordBankWebhook(bus, adapter)
	registerFailPayout(bus, adapter)
	registerRetryPayout(bus, adapter)
}

func registerQueuePayout(bus *command.Bus, adapter persistence.Adapter[domain.Payout, domain.Event]) {
	handler := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.QueuePayout) string { return cmd.PayoutID },
		domain.DecideQueuePayout,
	)
	command.MustRegister(bus, handler)
	command.MustRegister(bus, command.Func[commands.QueuePayout](func(ctx context.Context, cmd commands.QueuePayout) error {
		return handler.Handle(ctx, domain.QueuePayout{
			PayoutID:    cmd.PayoutID,
			ExpenseID:   cmd.ExpenseID,
			SubmitterID: cmd.SubmitterID,
			AmountCents: cmd.AmountCents,
			Currency:    cmd.Currency,
			CostCenter:  cmd.CostCenter,
		})
	}))
}

func registerRecordBankWebhook(bus *command.Bus, adapter persistence.Adapter[domain.Payout, domain.Event]) {
	handler := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.RecordBankWebhook) string { return cmd.PayoutID },
		domain.DecideRecordBankWebhook,
	)
	command.MustRegister(bus, handler)
	command.MustRegister(bus, command.Func[commands.RecordBankWebhook](func(ctx context.Context, cmd commands.RecordBankWebhook) error {
		return handler.Handle(ctx, domain.RecordBankWebhook{
			PayoutID:      cmd.PayoutID,
			WebhookID:     cmd.WebhookID,
			Status:        cmd.Status,
			BankReference: cmd.BankReference,
			Reason:        cmd.Reason,
		})
	}))
}

func registerFailPayout(bus *command.Bus, adapter persistence.Adapter[domain.Payout, domain.Event]) {
	handler := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.FailPayout) string { return cmd.PayoutID },
		domain.DecideFailPayout,
	)
	command.MustRegister(bus, handler)
	command.MustRegister(bus, command.Func[commands.FailPayout](func(ctx context.Context, cmd commands.FailPayout) error {
		return handler.Handle(ctx, domain.FailPayout{
			PayoutID: cmd.PayoutID,
			Reason:   cmd.Reason,
		})
	}))
}

func registerRetryPayout(bus *command.Bus, adapter persistence.Adapter[domain.Payout, domain.Event]) {
	handler := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.RetryPayout) string { return cmd.PayoutID },
		domain.DecideRetryPayout,
	)
	command.MustRegister(bus, handler)
	command.MustRegister(bus, command.Func[commands.RetryPayout](func(ctx context.Context, cmd commands.RetryPayout) error {
		return handler.Handle(ctx, domain.RetryPayout{
			PayoutID:    cmd.PayoutID,
			RequestedBy: cmd.RequestedBy,
		})
	}))
}
