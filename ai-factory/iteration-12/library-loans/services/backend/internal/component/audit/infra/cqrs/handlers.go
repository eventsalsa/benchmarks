package cqrs

import (
	"context"
	"errors"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	auditpersist "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/audit/public"
	auditqueriesv1 "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"
)

func ClassifyError(err error) error {
	if errors.Is(err, domain.ErrInvalidAuditPayload) {
		return errors.Join(public.ErrInvalidInput, err)
	}
	return nil
}

func Register(cmdBus *command.Bus, qryBus *query.Bus, repo *auditpersist.Repo, adapter persistence.Adapter[domain.AuditEntry, any]) error {
	record, err := persistence.NewCommandHandler(adapter,
		func(cmd domain.RecordReturnAudit) string { return cmd.EntryID },
		domain.DecideRecordReturnAudit,
	)
	if err != nil {
		return err
	}
	if err := command.Register(cmdBus, record); err != nil {
		return err
	}

	return query.Register(qryBus, query.Func[*auditqueriesv1.ListAuditRecords, *auditqueriesv1.AuditRecordList](
		func(ctx context.Context, q *auditqueriesv1.ListAuditRecords) (*auditqueriesv1.AuditRecordList, error) {
			return repo.ListAuditRecords(ctx, q.GetLoanId())
		},
	))
}
