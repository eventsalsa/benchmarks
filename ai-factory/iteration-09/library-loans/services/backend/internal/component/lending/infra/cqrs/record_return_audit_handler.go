package cqrs

import (
	cqrscommand "eventsalsa.dev/cqrs/command"
	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"example.com/library-lending/backend/internal/component/lending/infra/persistence"
	"github.com/jackc/pgx/v5"
)

func recordReturnAuditHandler(deps Dependencies) cqrscommand.Handler[domain.RecordReturnAudit] {
	cfg := stateConfig(
		deps,
		func(tx pgx.Tx) cqrspersistence.StateRepository[domain.ReturnAuditState] {
			return persistence.NewReturnAuditRepository(tx)
		},
		domain.InitialReturnAudit,
		domain.EvolveReturnAudit,
	)
	return newHandler(cfg, func(cmd domain.RecordReturnAudit) string { return cmd.LoanID }, domain.DecideRecordReturnAudit)
}
