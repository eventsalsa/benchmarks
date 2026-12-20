package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	expensecommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/commands"
)

func NewAddReceiptLineHandler(adapter persistence.Adapter[domain.State, any]) command.Handler[expensecommands.AddReceiptLineV1] {
	inner := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.AddReceiptLine) string { return cmd.ExpenseID },
		domain.DecideAddReceiptLine,
	)
	return command.Func[expensecommands.AddReceiptLineV1](func(ctx context.Context, cmd expensecommands.AddReceiptLineV1) error {
		return inner.Handle(ctx, domain.AddReceiptLine{
			ExpenseID:   cmd.ExpenseID,
			EmployeeID:  cmd.EmployeeID,
			LineID:      cmd.LineID,
			Merchant:    cmd.Merchant,
			AmountCents: cmd.AmountCents,
		})
	})
}
