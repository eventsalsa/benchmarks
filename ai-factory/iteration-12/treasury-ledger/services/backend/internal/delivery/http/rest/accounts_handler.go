package rest

import (
	"context"
	"time"
	"uuid"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	ledgercommandsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/commands/v1"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/delivery/http/rest/oapi"
)

func toAccountResponse(v *ledgerqueriesv1.AccountBalanceView) oapi.AccountBalanceResponse {
	id, _ := uuid.Parse(v.GetAccountId())
	res := oapi.AccountBalanceResponse{
		AccountID:    id,
		OwnerName:    v.GetOwnerName(),
		Currency:     v.GetCurrency(),
		AccountLast4: v.GetAccountLast4(),
		BalanceCents: v.GetBalanceCents(),
		OpenedAt:     v.GetOpenedAt().AsTime().UTC(),
	}
	if ts := v.GetUpdatedAt(); ts != nil && ts.IsValid() {
		res.UpdatedAt = oapi.NewOptDateTime(ts.AsTime().UTC())
	}
	return res
}

func toEntryResponse(e *ledgerqueriesv1.LedgerEntryLegView) oapi.LedgerEntryLegResponse {
	entryID, _ := uuid.Parse(e.GetEntryId())
	transferID, _ := uuid.Parse(e.GetTransferId())
	accountID, _ := uuid.Parse(e.GetAccountId())
	return oapi.LedgerEntryLegResponse{
		EntryID:     entryID,
		TransferID:  transferID,
		AccountID:   accountID,
		Direction:   oapi.LedgerEntryLegResponseDirection(e.GetDirection()),
		AmountCents: e.GetAmountCents(),
		Currency:    e.GetCurrency(),
		PostedAt:    e.GetPostedAt().AsTime().UTC(),
	}
}

// OpenAccount handles POST /v1/accounts.
func (h *Handler) OpenAccount(ctx context.Context, req *oapi.OpenAccountRequest) (oapi.OpenAccountRes, error) {
	accountID := uuid.NewV7()
	if req.AccountID.Set {
		accountID = req.AccountID.Value
	}
	now := time.Now().UTC()
	err := h.ledgerCmd.Dispatch(ctx, &ledgercommandsv1.OpenAccount{
		AccountId:     accountID.String(),
		OwnerName:     req.OwnerName,
		Currency:      req.Currency,
		AccountNumber: req.AccountNumber,
		RoutingNumber: req.RoutingNumber,
		OpenedAt:      timestamppb.New(now),
	})
	if err != nil {
		return mapError(err), nil
	}
	view, err := query.Execute[*ledgerqueriesv1.AccountBalanceView](ctx, h.ledgerQry, &ledgerqueriesv1.GetAccount{
		AccountId: accountID.String(),
	})
	if err != nil {
		return mapError(err), nil
	}
	res := toAccountResponse(view)
	return &res, nil
}

// ListAccounts handles GET /v1/accounts.
func (h *Handler) ListAccounts(ctx context.Context) (oapi.ListAccountsRes, error) {
	list, err := query.Execute[*ledgerqueriesv1.AccountBalanceList](ctx, h.ledgerQry, &ledgerqueriesv1.ListAccounts{})
	if err != nil {
		return mapError(err), nil
	}
	out := make([]oapi.AccountBalanceResponse, 0, len(list.GetAccounts()))
	for _, a := range list.GetAccounts() {
		out = append(out, toAccountResponse(a))
	}
	return &oapi.AccountListResponse{Accounts: out}, nil
}

// GetAccount handles GET /v1/accounts/{accountId}.
func (h *Handler) GetAccount(ctx context.Context, params oapi.GetAccountParams) (oapi.GetAccountRes, error) {
	view, err := query.Execute[*ledgerqueriesv1.AccountBalanceView](ctx, h.ledgerQry, &ledgerqueriesv1.GetAccount{
		AccountId: params.AccountId.String(),
	})
	if err != nil {
		return mapError(err), nil
	}
	res := toAccountResponse(view)
	return &res, nil
}

// ListAccountEntries handles GET /v1/accounts/{accountId}/entries.
func (h *Handler) ListAccountEntries(ctx context.Context, params oapi.ListAccountEntriesParams) (oapi.ListAccountEntriesRes, error) {
	list, err := query.Execute[*ledgerqueriesv1.LedgerEntryList](ctx, h.ledgerQry, &ledgerqueriesv1.ListLedgerEntries{
		AccountId: params.AccountId.String(),
	})
	if err != nil {
		return mapError(err), nil
	}
	out := make([]oapi.LedgerEntryLegResponse, 0, len(list.GetEntries()))
	for _, e := range list.GetEntries() {
		out = append(out, toEntryResponse(e))
	}
	return &oapi.LedgerEntryListResponse{Entries: out}, nil
}

// ListEntries handles GET /v1/entries.
func (h *Handler) ListEntries(ctx context.Context) (oapi.ListEntriesRes, error) {
	list, err := query.Execute[*ledgerqueriesv1.LedgerEntryList](ctx, h.ledgerQry, &ledgerqueriesv1.ListLedgerEntries{})
	if err != nil {
		return mapError(err), nil
	}
	out := make([]oapi.LedgerEntryLegResponse, 0, len(list.GetEntries()))
	for _, e := range list.GetEntries() {
		out = append(out, toEntryResponse(e))
	}
	return &oapi.LedgerEntryListResponse{Entries: out}, nil
}
