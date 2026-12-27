package cqrs

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	auditdb "github.com/example/library-loans/services/backend/internal/component/audit/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/audit/public"
	qryv1 "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/cqrsbus"
	"github.com/example/library-loans/services/backend/internal/shared/protohelp"
)

// ClassifyError maps expected audit domain refusals to command.Reject.
func ClassifyError(err error) error {
	if errors.Is(err, domain.ErrInvalidAuditEntry) {
		return command.Reject(fmt.Errorf("%w: %s", public.ErrInvalidRequest, err.Error()))
	}
	return nil
}

// RegisterCommandHandlers binds internal audit command handlers onto bus.
func RegisterCommandHandlers(bus *command.Bus, adapter persistence.Adapter[domain.AuditRecord, any]) error {
	recH, err := persistence.NewCommandHandler(
		adapter,
		func(cmd domain.RecordAuditEntry) string { return cmd.RecordID },
		domain.DecideRecordAuditEntry,
	)
	if err != nil {
		return err
	}
	return command.Register(bus, recH)
}

// RegisterQueryHandlers binds all public audit queries onto bus.
func RegisterQueryHandlers(bus *query.Bus, qs *auditdb.QueryStore) error {
	return query.Register(bus, cqrsbus.QryFunc[*qryv1.ListAuditRecords, *qryv1.ListAuditRecordsResponse](func(ctx context.Context, q *qryv1.ListAuditRecords) (*qryv1.ListAuditRecordsResponse, error) {
		rows, total, err := qs.ListAuditRecords(ctx, auditdb.AuditFilter{
			PatronID: q.PatronId,
			CopyID:   q.CopyId,
			LoanID:   q.LoanId,
			Action:   q.Action,
			Limit:    int(q.GetLimit()),
			Offset:   int(q.GetOffset()),
		})
		if err != nil {
			return nil, err
		}
		out := make([]*qryv1.AuditRecordView, 0, len(rows))
		for _, r := range rows {
			out = append(out, &qryv1.AuditRecordView{
				RecordId:    r.RecordID,
				Action:      r.Action,
				LoanId:      r.LoanID,
				PatronId:    r.PatronID,
				CopyId:      r.CopyID,
				Damaged:     r.Damaged,
				OverdueDays: r.OverdueDays,
				OccurredAt:  protohelp.ProtoFromTime(r.OccurredAt),
			})
		}
		return &qryv1.ListAuditRecordsResponse{
			Records: out,
			Total:   protohelp.ClampInt32(total),
		}, nil
	}))
}
