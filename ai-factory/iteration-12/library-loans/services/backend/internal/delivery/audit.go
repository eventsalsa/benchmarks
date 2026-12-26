package delivery

import (
	"context"

	"eventsalsa.dev/cqrs/query"

	auditqueriesv1 "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/delivery/oas"
)

func (h *Handler) ListAuditRecords(ctx context.Context, params oas.ListAuditRecordsParams) (oas.ListAuditRecordsRes, error) {
	list, err := query.Execute[*auditqueriesv1.AuditRecordList](ctx, h.qryBus, &auditqueriesv1.ListAuditRecords{
		LoanId: params.LoanID.Or(""),
	})
	if err != nil {
		return h.NewError(ctx, err), nil
	}
	out := make(oas.ListAuditRecordsOKApplicationJSON, 0, len(list.GetRecords()))
	for _, r := range list.GetRecords() {
		item := oas.AuditRecordResponse{
			EntryID:     r.GetEntryId(),
			LoanID:      r.GetLoanId(),
			PatronID:    r.GetPatronId(),
			CopyID:      r.GetCopyId(),
			Damaged:     r.GetDamaged(),
			OverdueDays: r.GetOverdueDays(),
		}
		if ts := r.GetReturnedAt(); ts != nil && ts.IsValid() {
			item.ReturnedAt = ts.AsTime().UTC()
		}
		if ts := r.GetRecordedAt(); ts != nil && ts.IsValid() {
			item.RecordedAt = ts.AsTime().UTC()
		}
		out = append(out, item)
	}
	return &out, nil
}
