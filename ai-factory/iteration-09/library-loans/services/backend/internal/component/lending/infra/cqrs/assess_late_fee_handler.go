package cqrs

import (
	cqrscommand "eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	"github.com/jackc/pgx/v5"
)

func assessLateFeeHandler(deps Dependencies) cqrscommand.Handler[domain.AssessLateFee] {
	cfg := stateConfig(
		deps,
		func(tx pgx.Tx) cqrspersistence.StateRepository[domain.LateFeeState] {
			return persistence.NewLateFeeRepository(tx)
		},
		domain.InitialLateFee,
		domain.EvolveLateFee,
	)
	return newHandler(cfg, func(cmd domain.AssessLateFee) string { return cmd.LoanID }, domain.DecideAssessLateFee)
}
