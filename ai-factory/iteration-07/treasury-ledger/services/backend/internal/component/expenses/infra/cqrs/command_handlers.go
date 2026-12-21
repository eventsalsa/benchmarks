package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/domain"
	"github.com/eventsalsa/benchmarks/treasury-ledger/services/backend/internal/component/expenses/public/commands"
)

// RegisterCommandHandlers registers domain and public Expense command handlers.
func RegisterCommandHandlers(bus *command.Bus, adapter persistence.Adapter[domain.Expense, domain.Event]) {
	registerSubmitExpense(bus, adapter)
	registerAttachReceipt(bus, adapter)
	registerApproveExpense(bus, adapter)
	registerRejectExpense(bus, adapter)
}

func registerSubmitExpense(bus *command.Bus, adapter persistence.Adapter[domain.Expense, domain.Event]) {
	handler := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.SubmitExpense) string { return cmd.ExpenseID },
		domain.DecideSubmitExpense,
	)
	command.MustRegister(bus, handler)
	command.MustRegister(bus, command.Func[commands.SubmitExpense](func(ctx context.Context, cmd commands.SubmitExpense) error {
		return handler.Handle(ctx, domain.SubmitExpense{
			ExpenseID:   cmd.ExpenseID,
			SubmitterID: cmd.SubmitterID,
			Title:       cmd.Title,
			AmountCents: cmd.AmountCents,
			Currency:    cmd.Currency,
		})
	}))
}

func registerAttachReceipt(bus *command.Bus, adapter persistence.Adapter[domain.Expense, domain.Event]) {
	handler := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.AttachReceipt) string { return cmd.ExpenseID },
		domain.DecideAttachReceipt,
	)
	command.MustRegister(bus, handler)
	command.MustRegister(bus, command.Func[commands.AttachReceipt](func(ctx context.Context, cmd commands.AttachReceipt) error {
		return handler.Handle(ctx, domain.AttachReceipt{
			ExpenseID:  cmd.ExpenseID,
			ReceiptID:  cmd.ReceiptID,
			StorageKey: cmd.StorageKey,
		})
	}))
}

func registerApproveExpense(bus *command.Bus, adapter persistence.Adapter[domain.Expense, domain.Event]) {
	handler := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.ApproveExpense) string { return cmd.ExpenseID },
		domain.DecideApproveExpense,
	)
	command.MustRegister(bus, handler)
	command.MustRegister(bus, command.Func[commands.ApproveExpense](func(ctx context.Context, cmd commands.ApproveExpense) error {
		return handler.Handle(ctx, domain.ApproveExpense{
			ExpenseID:  cmd.ExpenseID,
			ApproverID: cmd.ApproverID,
			CostCenter: cmd.CostCenter,
		})
	}))
}

func registerRejectExpense(bus *command.Bus, adapter persistence.Adapter[domain.Expense, domain.Event]) {
	handler := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.RejectExpense) string { return cmd.ExpenseID },
		domain.DecideRejectExpense,
	)
	command.MustRegister(bus, handler)
	command.MustRegister(bus, command.Func[commands.RejectExpense](func(ctx context.Context, cmd commands.RejectExpense) error {
		return handler.Handle(ctx, domain.RejectExpense{
			ExpenseID:  cmd.ExpenseID,
			ApproverID: cmd.ApproverID,
			Reason:     cmd.Reason,
		})
	}))
}
