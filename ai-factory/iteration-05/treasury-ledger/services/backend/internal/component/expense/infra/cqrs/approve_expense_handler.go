package cqrs

import (
	"context"
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	expensecommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/commands"
)

func NewApproveExpenseHandler(
	adapter persistence.Adapter[domain.State, any],
	clock func() time.Time,
) command.Handler[expensecommands.ApproveExpenseV1] {
	inner := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.ApproveExpense) string { return cmd.ExpenseID },
		domain.DecideApproveExpense,
	)
	return command.Func[expensecommands.ApproveExpenseV1](func(ctx context.Context, cmd expensecommands.ApproveExpenseV1) error {
		return inner.Handle(ctx, domain.ApproveExpense{
			ExpenseID:  cmd.ExpenseID,
			ApproverID: cmd.ApproverID,
			CostCenter: cmd.CostCenter,
			ApprovedAt: clock().UTC(),
		})
	})
}
