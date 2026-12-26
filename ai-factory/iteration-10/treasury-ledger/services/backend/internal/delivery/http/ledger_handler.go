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

func (h *Handler) GetAccountBalances(ctx context.Context, params openapi.GetAccountBalancesParams) (openapi.GetAccountBalancesRes, error) {
	items, err := query.Execute[[]qv1.AccountBalance](ctx, h.queryBus, qv1.GetAccountBalances{
		AccountID: params.AccountID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]openapi.AccountBalance, 0, len(items))
	for _, b := range items {
		out = append(out, openapi.AccountBalance{
			AccountID:          b.AccountID,
			Currency:           b.Currency,
			TotalDebitedMinor:  b.TotalDebitedMinor,
			TotalCreditedMinor: b.TotalCreditedMinor,
			NetBalanceMinor:    b.NetBalanceMinor,
			UpdatedAt:          b.UpdatedAt,
		})
	}
	return &openapi.AccountBalancesResponse{
		AccountID: params.AccountID,
		Balances:  out,
	}, nil
}

func (h *Handler) ListJournalEntries(ctx context.Context, params openapi.ListJournalEntriesParams) (openapi.ListJournalEntriesRes, error) {
	q := qv1.ListJournalEntries{
		AccountID: params.AccountID.Or(""),
		Limit:     params.Limit.Or(50),
	}
	if params.TransferID.IsSet() {
		q.TransferID = params.TransferID.Value.String()
	}
	items, err := query.Execute[[]qv1.JournalEntrySummary](ctx, h.queryBus, q)
	if err != nil {
		return nil, err
	}
	out := make([]openapi.JournalEntrySummary, 0, len(items))
	for _, e := range items {
		eid, _ := uuid.Parse(e.EntryID)
		tid, _ := uuid.Parse(e.TransferID)
		dto := openapi.JournalEntrySummary{
			EntryID:              eid,
			TransferID:           tid,
			SourceAccountID:      e.SourceAccountID,
			DestinationAccountID: e.DestinationAccountID,
			AmountMinor:          e.AmountMinor,
			Currency:             e.Currency,
			ProviderReference:    e.ProviderReference,
			Status:               e.Status,
			ReversalReason:       openapi.NewOptString(e.ReversalReason),
			PostedAt:             e.PostedAt,
			UpdatedAt:            e.UpdatedAt,
		}
		if e.ReversedAt != nil {
			dto.ReversedAt = openapi.NewOptNilDateTime(*e.ReversedAt)
		}
		out = append(out, dto)
	}
	return &openapi.JournalEntryListResponse{Entries: out}, nil
}

func (h *Handler) ReverseJournalEntry(ctx context.Context, req *openapi.ReverseJournalEntryRequest, params openapi.ReverseJournalEntryParams) (openapi.ReverseJournalEntryRes, error) {
	err := h.cmdBus.Dispatch(ctx, cmdv1.ReverseJournalEntry{
		EntryID:    params.EntryID.String(),
		Reason:     req.Reason,
		ReversedAt: time.Now().UTC(),
	})
	if err != nil {
		switch {
		case errors.Is(err, public.ErrInvalidJournalEntryInput):
			e := openapi.ErrorResponse(errorResponse("invalid_request", "invalid reversal request"))
			return (*openapi.ReverseJournalEntryBadRequest)(&e), nil
		case errors.Is(err, public.ErrJournalEntryNotFound):
			e := openapi.ErrorResponse(errorResponse("not_found", "journal entry not found"))
			return (*openapi.ReverseJournalEntryNotFound)(&e), nil
		case errors.Is(err, public.ErrInvalidJournalEntryState):
			e := openapi.ErrorResponse(errorResponse("conflict", "journal entry cannot be reversed"))
			return (*openapi.ReverseJournalEntryConflict)(&e), nil
		default:
			return nil, err
		}
	}
	return &openapi.JournalEntryAcceptedResponse{EntryID: params.EntryID}, nil
}
