package cqrs

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	expensecommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/commands"
)

func NewRejectExpenseHandler(
	adapter persistence.Adapter[domain.State, any],
	clock func() time.Time,
) command.Handler[expensecommands.RejectExpenseV1] {
	inner := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.RejectExpense) string { return cmd.ExpenseID },
		domain.DecideRejectExpense,
	)
	return command.Func[expensecommands.RejectExpenseV1](func(ctx context.Context, cmd expensecommands.RejectExpenseV1) error {
		return inner.Handle(ctx, domain.RejectExpense{
			ExpenseID:  cmd.ExpenseID,
			ApproverID: cmd.ApproverID,
			Reason:     cmd.Reason,
			RejectedAt: clock().UTC(),
		})
	})
}
