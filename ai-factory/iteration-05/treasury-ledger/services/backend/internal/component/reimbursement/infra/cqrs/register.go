package cqrs

import (
	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/domain"
	reimbursementqueries "github.com/eventsalsa/benchmarks/ai-factory/iteration-05/treasury-ledger/services/backend/internal/component/reimbursement/public/queries"
)

func RegisterCommands(bus *command.Bus, adapter persistence.Adapter[domain.State, any]) error {
	requestPayout := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.RequestPayout) string { return cmd.ReimbursementID },
		domain.DecideRequestPayout,
	)
	if err := command.Register[domain.RequestPayout](bus, requestPayout); err != nil {
		return err
	}
	succeeded := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.MarkPayoutSucceeded) string { return cmd.ReimbursementID },
		domain.DecideMarkPayoutSucceeded,
	)
	if err := command.Register[domain.MarkPayoutSucceeded](bus, succeeded); err != nil {
		return err
	}
	failed := persistence.MustNewCommandHandler(
		adapter,
		func(cmd domain.MarkPayoutFailed) string { return cmd.ReimbursementID },
		domain.DecideMarkPayoutFailed,
	)
	return command.Register[domain.MarkPayoutFailed](bus, failed)
}

func RegisterQueries(adapter *query.Bus, db cqrspostgres.TxBeginner, read ReimbursementSummaryReader) error {
	return query.Register[reimbursementqueries.GetReimbursementV1, reimbursementqueries.ReimbursementSummaryV1](
		adapter,
		NewGetReimbursementHandler(db, read),
	)
}
