package delivery

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	qryv1 "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"
	openapi "github.com/example/library-loans/services/backend/internal/delivery/openapi/v1"
)

func (h *Handler) ListAuditRecords(ctx context.Context, params openapi.ListAuditRecordsParams) (openapi.ListAuditRecordsRes, error) {
	q := &qryv1.ListAuditRecords{
		Limit:  clampInt32(params.Limit.Or(50)),
		Offset: clampInt32(params.Offset.Or(0)),
	}
	if params.PatronID.Set {
		s := params.PatronID.Value.String()
		q.PatronId = &s
	}
	if params.CopyID.Set {
		s := params.CopyID.Value.String()
		q.CopyId = &s
	}
	if params.LoanID.Set {
		s := params.LoanID.Value.String()
		q.LoanId = &s
	}
	if params.Action.Set {
		s := string(params.Action.Value)
		q.Action = &s
	}
	resp, err := query.Execute[*qryv1.ListAuditRecordsResponse](ctx, h.auditQry, q)
	if err != nil {
		return nil, err
	}
	out := make([]openapi.AuditRecordResponse, 0, len(resp.GetRecords()))
	for _, r := range resp.GetRecords() {
		out = append(out, openapi.AuditRecordResponse{
			RecordID:    mustParseUUID(r.GetRecordId()),
			Action:      r.GetAction(),
			LoanID:      mustParseUUID(r.GetLoanId()),
			PatronID:    mustParseUUID(r.GetPatronId()),
			CopyID:      mustParseUUID(r.GetCopyId()),
			Damaged:     r.GetDamaged(),
			OverdueDays: r.GetOverdueDays(),
			OccurredAt:  r.GetOccurredAt().AsTime().UTC(),
		})
	}
	return &openapi.ListAuditRecordsResponse{Records: out, Total: int(resp.GetTotal())}, nil
}
