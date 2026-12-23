package lendinghttp

import (
	"context"

	"eventsalsa.dev/cqrs/query"
	publicqueries "example.com/library-lending/backend/internal/component/lending/public/queries/v1"
	"example.com/library-lending/backend/internal/delivery/http/lending/ogen"
)

func (h *Handler) ListReturnAudits(ctx context.Context, params ogen.ListReturnAuditsParams) (*ogen.ReturnAuditList, error) {
	loanID := ""
	if value, ok := params.LoanID.Get(); ok && value != "" {
		canonical, err := canonicalUUID(value)
		if err != nil {
			return nil, err
		}
		loanID = canonical
	}
	view, err := query.Execute[publicqueries.ReturnAuditListView](ctx, h.queries, publicqueries.ListReturnAudits{LoanID: loanID})
	if err != nil {
		return nil, err
	}
	items := make([]ogen.ReturnAudit, 0, len(view.Items))
	for _, item := range view.Items {
		items = append(items, ogen.ReturnAudit{
			LoanID:       item.LoanID,
			CopyID:       item.CopyID,
			PatronID:     item.PatronID,
			ReturnedAt:   item.ReturnedAt,
			Condition:    ogen.ReturnAuditCondition(item.Condition),
			OverdueDays:  item.OverdueDays,
			LateFeeCents: item.LateFeeCents,
		})
	}
	return &ogen.ReturnAuditList{Items: items}, nil
}
