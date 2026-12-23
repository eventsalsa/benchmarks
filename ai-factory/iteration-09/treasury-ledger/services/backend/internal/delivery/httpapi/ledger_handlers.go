package httpapi

import (
	"context"
	"errors"
	"net/http"
	"uuid"

	"eventsalsa.dev/cqrs/query"

	ledgerpublic "example.com/treasury-ledger/internal/component/ledger/public"
	ledgerqueries "example.com/treasury-ledger/internal/component/ledger/public/queries/v1"
	"example.com/treasury-ledger/internal/delivery/httpapi/ogen"
)

// GetLedgerPosting implements GET /v1/ledger/postings/{transfer_id}.
func (h *Handler) GetLedgerPosting(ctx context.Context, params ogen.GetLedgerPostingParams) (*ogen.LedgerPosting, error) {
	posting, err := query.Execute[ledgerqueries.LedgerPosting](ctx, h.queries, ledgerqueries.GetLedgerPosting{
		TransferID: params.TransferID.String(),
	})
	if err != nil {
		if errors.Is(err, ledgerpublic.ErrPostingNotFound) {
			return nil, errorResponse(http.StatusNotFound, "posting_not_found", "ledger posting not found")
		}
		return nil, errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
	transferID, err := uuid.Parse(posting.TransferID)
	if err != nil {
		return nil, errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
	return &ogen.LedgerPosting{
		TransferID:      transferID,
		DebitAccountID:  posting.DebitAccountID,
		CreditAccountID: posting.CreditAccountID,
		AmountMinor:     posting.AmountMinor,
		Currency:        posting.Currency,
		SettledAt:       posting.SettledAt,
		PostedAt:        posting.PostedAt,
	}, nil
}

// GetLedgerAccountBalances implements GET /v1/ledger/accounts/{account_id}/balances.
func (h *Handler) GetLedgerAccountBalances(ctx context.Context, params ogen.GetLedgerAccountBalancesParams) ([]ogen.AccountBalance, error) {
	balances, err := query.Execute[[]ledgerqueries.AccountBalance](ctx, h.queries, ledgerqueries.GetAccountBalances{
		AccountID: params.AccountID,
		Currency:  params.Currency.Or(""),
	})
	if err != nil {
		return nil, errorResponse(http.StatusInternalServerError, "internal_error", "internal server error")
	}
	out := make([]ogen.AccountBalance, 0, len(balances))
	for _, balance := range balances {
		out = append(out, ogen.AccountBalance{
			AccountID:        balance.AccountID,
			Currency:         balance.Currency,
			DebitTotalMinor:  balance.DebitTotalMinor,
			CreditTotalMinor: balance.CreditTotalMinor,
			BalanceMinor:     balance.BalanceMinor,
		})
	}
	return out, nil
}
