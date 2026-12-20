package cqrs

import (
	"time"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/domain"
	expensecommands "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/commands"
	expensequeries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/expense/public/queries"
)

func RegisterCommands(
	bus *command.Bus,
	adapter persistence.Adapter[domain.State, any],
	clock func() time.Time,
) error {
	if err := command.Register[expensecommands.SubmitExpenseV1](bus, NewSubmitExpenseHandler(adapter)); err != nil {
		return err
	}
	if err := command.Register[expensecommands.AddReceiptLineV1](bus, NewAddReceiptLineHandler(adapter)); err != nil {
		return err
	}
	if err := command.Register[expensecommands.ApproveExpenseV1](bus, NewApproveExpenseHandler(adapter, clock)); err != nil {
		return err
	}
	return command.Register[expensecommands.RejectExpenseV1](bus, NewRejectExpenseHandler(adapter, clock))
}

func RegisterQueries(adapter *query.Bus, db cqrspostgres.TxBeginner, read ExpenseSummaryReader) error {
	return query.Register[expensequeries.GetExpenseV1, expensequeries.ExpenseSummaryV1](adapter, NewGetExpenseHandler(db, read))
}
