package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/domain"
	"github.com/eventsalsa/benchmarks/ai-factory/iteration-06/treasury-ledger/services/backend/internal/component/expenses/public/commands"
)

func (h *Handlers) registerAttachReceipt(bus *command.Bus) error {
	handler, err := persistence.NewCommandHandler[domain.Expense, any, *commands.AttachReceipt](
		h.adapter,
		func(cmd *commands.AttachReceipt) string { return streamID(cmd.GetExpenseId()) },
		func(state domain.Expense, cmd *commands.AttachReceipt) ([]any, error) {
			return domain.DecideAttachReceipt(state, domain.AttachReceipt{
				ExpenseID:  cmd.GetExpenseId(),
				EmployeeID: cmd.GetEmployeeId(),
				ReceiptID:  cmd.GetReceiptId(),
				Filename:   cmd.GetFilename(),
				AttachedAt: h.timestamp(),
			})
		},
	)
	if err != nil {
		return err
	}
	return command.Register(bus, handler)
}
