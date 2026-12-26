package cqrs

import (
	"context"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/audit/public"
)

func Register(cb *command.Bus, qb *query.Bus, repo *persistence.AuditRepository) {
	command.MustRegister(cb, command.Func[public.RecordCheckoutAudit](func(ctx context.Context, cmd public.RecordCheckoutAudit) error {
		return repo.RecordCheckout(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.RecordReturnAudit](func(ctx context.Context, cmd public.RecordReturnAudit) error {
		return repo.RecordReturn(ctx, cmd)
	}))
	command.MustRegister(cb, command.Func[public.RecordLateFeeAudit](func(ctx context.Context, cmd public.RecordLateFeeAudit) error {
		return repo.RecordLateFee(ctx, cmd)
	}))

	query.MustRegister(qb, query.Func[public.ListAuditRecords, []public.AuditRecordView](func(ctx context.Context, q public.ListAuditRecords) ([]public.AuditRecordView, error) {
		return repo.List(ctx, q)
	}))
}
