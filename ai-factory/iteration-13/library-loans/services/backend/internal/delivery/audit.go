package delivery

import (
	"context"

	"uuid"

	"eventsalsa.dev/cqrs/query"

	auditqueries "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

func (s *Server) ListReturnAuditLogs(ctx context.Context, params oas.ListReturnAuditLogsParams) (oas.ListReturnAuditLogsRes, error) {
	loanID := ""
	if params.LoanID.IsSet() {
		loanID = params.LoanID.Value.String()
	}
	patronID := ""
	if params.PatronID.IsSet() {
		patronID = params.PatronID.Value.String()
	}
	copyID := ""
	if params.CopyID.IsSet() {
		copyID = params.CopyID.Value.String()
	}
	res, err := query.Execute[*auditqueries.ListReturnAuditLogsResult](ctx, s.queryBus, &auditqueries.ListReturnAuditLogs{
		LoanId:   loanID,
		PatronId: patronID,
		CopyId:   copyID,
		Limit:    params.Limit.Or(50),
		Offset:   params.Offset.Or(0),
	})
	if err != nil {
		return nil, err
	}
	items := make([]oas.ReturnAudit, 0, len(res.GetItems()))
	for _, it := range res.GetItems() {
		items = append(items, oas.ReturnAudit{
			AuditID:     uuid.MustParse(it.GetAuditId()),
			LoanID:      uuid.MustParse(it.GetLoanId()),
			PatronID:    uuid.MustParse(it.GetPatronId()),
			CopyID:      uuid.MustParse(it.GetCopyId()),
			Condition:   it.GetCondition(),
			OverdueDays: it.GetOverdueDays(),
			ReturnedAt:  it.GetReturnedAt().AsTime().UTC(),
			DueAt:       it.GetDueAt().AsTime().UTC(),
			RecordedAt:  it.GetRecordedAt().AsTime().UTC(),
		})
	}
	return &oas.ReturnAuditListResponse{Items: items, Total: res.GetTotal()}, nil
}
