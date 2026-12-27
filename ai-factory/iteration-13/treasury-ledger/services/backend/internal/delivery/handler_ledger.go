package delivery

import (
	"context"
	"errors"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	ledgerpublic "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/gen"
)

func (h *Handler) GetAccountBalance(ctx context.Context, params gen.GetAccountBalanceParams) (gen.GetAccountBalanceRes, error) {
	bal, err := query.Execute[*ledgerqueriesv1.AccountBalance](ctx, h.queryBus, &ledgerqueriesv1.GetAccountBalance{
		AccountId: params.AccountId.String(),
	})
	if err != nil {
		switch {
		case errors.Is(err, ledgerpublic.ErrAccountNotFound):
			r := gen.GetAccountBalanceNotFound(errResp("account not found"))
			return &r, nil
		case errors.Is(err, ledgerpublic.ErrInvalidAccountRequest):
			r := gen.GetAccountBalanceBadRequest(errResp("invalid request"))
			return &r, nil
		default:
			r := gen.GetAccountBalanceInternalServerError(errResp("internal error"))
			return &r, nil
		}
	}
	return &gen.AccountBalance{
		AccountID:      uuid.MustParse(bal.GetAccountId()),
		Currency:       bal.GetCurrency(),
		AvailableMinor: bal.GetAvailableMinor(),
		PostedMinor:    bal.GetPostedMinor(),
		Version:        bal.GetVersion(),
		UpdatedAt:      bal.GetUpdatedAt().AsTime().UTC(),
	}, nil
}

func (h *Handler) ListLedgerEntries(ctx context.Context, params gen.ListLedgerEntriesParams) (gen.ListLedgerEntriesRes, error) {
	var accountID, transferID, currency, entryType, from, to string
	if params.AccountID.Set {
		accountID = params.AccountID.Value.String()
	}
	if params.TransferID.Set {
		transferID = params.TransferID.Value.String()
	}
	if params.Currency.Set {
		currency = params.Currency.Value
	}
	if params.EntryType.Set {
		entryType = string(params.EntryType.Value)
	}
	if params.From.Set {
		from = params.From.Value
	}
	if params.To.Set {
		to = params.To.Value
	}
	var limit, offset int32
	if params.Limit.Set {
		limit = clampInt32(params.Limit.Value)
	}
	if params.Offset.Set {
		offset = clampInt32(params.Offset.Value)
	}
	res, err := query.Execute[*ledgerqueriesv1.ListLedgerEntriesResult](ctx, h.queryBus, &ledgerqueriesv1.ListLedgerEntries{
		AccountId:  accountID,
		TransferId: transferID,
		Currency:   currency,
		EntryType:  entryType,
		From:       from,
		To:         to,
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		if errors.Is(err, ledgerpublic.ErrInvalidAccountRequest) {
			r := gen.ListLedgerEntriesBadRequest(errResp("invalid request"))
			return &r, nil
		}
		r := gen.ListLedgerEntriesInternalServerError(errResp("internal error"))
		return &r, nil
	}
	entries := make([]gen.LedgerEntry, 0, len(res.GetEntries()))
	for _, e := range res.GetEntries() {
		item := gen.LedgerEntry{
			EntryID:        uuid.MustParse(e.GetEntryId()),
			JournalEntryID: uuid.MustParse(e.GetJournalEntryId()),
			TransferID:     uuid.MustParse(e.GetTransferId()),
			AccountID:      uuid.MustParse(e.GetAccountId()),
			Direction:      e.GetDirection(),
			AmountMinor:    e.GetAmountMinor(),
			Currency:       e.GetCurrency(),
			ProviderRef:    e.GetProviderRef(),
			EntryType:      gen.LedgerEntryEntryType(e.GetEntryType()),
			PostedAt:       e.GetPostedAt().AsTime().UTC(),
		}
		if e.ReversalReason != nil {
			item.ReversalReason = gen.NewOptString(e.GetReversalReason())
		}
		entries = append(entries, item)
	}
	return &gen.ListLedgerEntriesResponse{
		Entries: entries,
		Total:   res.GetTotal(),
	}, nil
}
