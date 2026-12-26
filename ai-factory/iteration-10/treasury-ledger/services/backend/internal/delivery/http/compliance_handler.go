package httpdelivery

import (
	"context"
	"errors"
	"time"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	"github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public"
	cmdv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	qv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/eventsalsa/treasury-ledger/services/backend/internal/delivery/http/openapi"
)

func (h *Handler) ListComplianceReviews(ctx context.Context, params openapi.ListComplianceReviewsParams) (openapi.ListComplianceReviewsRes, error) {
	q := qv1.ListComplianceReviews{
		Status: params.Status.Or(""),
		Limit:  params.Limit.Or(50),
	}
	if params.TransferID.IsSet() {
		q.TransferID = params.TransferID.Value.String()
	}
	items, err := query.Execute[[]qv1.ComplianceReviewSummary](ctx, h.queryBus, q)
	if err != nil {
		return nil, err
	}
	out := make([]openapi.ComplianceReviewSummary, 0, len(items))
	for _, r := range items {
		eid, _ := uuid.Parse(r.EntryID)
		tid, _ := uuid.Parse(r.TransferID)
		dto := openapi.ComplianceReviewSummary{
			EntryID:           eid,
			TransferID:        tid,
			AmountMinor:       r.AmountMinor,
			Currency:          r.Currency,
			SettlementRail:    r.SettlementRail,
			SettlementBatchID: r.SettlementBatchID,
			Status:            r.Status,
			DecisionNotes:     openapi.NewOptString(r.DecisionNotes),
			RequestedAt:       r.RequestedAt,
			UpdatedAt:         r.UpdatedAt,
		}
		if r.CompletedAt != nil {
			dto.CompletedAt = openapi.NewOptNilDateTime(*r.CompletedAt)
		}
		out = append(out, dto)
	}
	return &openapi.ComplianceReviewListResponse{Reviews: out}, nil
}

func (h *Handler) CompleteComplianceReview(ctx context.Context, req *openapi.CompleteComplianceReviewRequest, params openapi.CompleteComplianceReviewParams) (openapi.CompleteComplianceReviewRes, error) {
	err := h.cmdBus.Dispatch(ctx, cmdv1.CompleteComplianceReview{
		EntryID:     params.EntryID.String(),
		Decision:    string(req.Decision),
		Notes:       req.Notes.Or(""),
		CompletedAt: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidJournalEntryInput):
			e := openapi.ErrorResponse(errorResponse("invalid_request", "invalid compliance review request"))
			return (*openapi.CompleteComplianceReviewBadRequest)(&e), nil
		case errors.Is(err, public.ErrJournalEntryNotFound):
			e := openapi.ErrorResponse(errorResponse("not_found", "compliance review not found"))
			return (*openapi.CompleteComplianceReviewNotFound)(&e), nil
		case errors.Is(err, public.ErrInvalidJournalEntryState):
			e := openapi.ErrorResponse(errorResponse("conflict", "compliance review cannot be completed in its current state"))
			return (*openapi.CompleteComplianceReviewConflict)(&e), nil
		default:
			return nil, err
		}
	}
	return &openapi.JournalEntryAcceptedResponse{EntryID: params.EntryID}, nil
}
