package cqrs

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

// GetAccountHandler serves *queriesv1.GetAccount from ledger.account_balances.
type GetAccountHandler struct {
	roDB cqrspostgres.TxBeginner
}

// NewGetAccountHandler constructs a GetAccountHandler.
func NewGetAccountHandler(roDB cqrspostgres.TxBeginner) *GetAccountHandler {
	return &GetAccountHandler{roDB: roDB}
}

// Handle executes the read-only account lookup.
func (h *GetAccountHandler) Handle(ctx context.Context, q *queriesv1.GetAccount) (*queriesv1.AccountBalance, error) {
	if q == nil || !shared.IsValidUUID(strings.TrimSpace(q.GetAccountId())) {
		return nil, public.ErrInvalidRequest
	}
	id := strings.TrimSpace(q.GetAccountId())

	var out queriesv1.AccountBalance
	var createdAt, updatedAt time.Time
	err := cqrspostgres.InReadTx(ctx, h.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		return tx.QueryRow(txCtx, `
			SELECT account_id, code, name, account_type, currency, status,
			       debit_total_minor, credit_total_minor, balance_minor,
			       version, created_at, updated_at
			FROM ledger.account_balances
			WHERE account_id = $1
		`, id).Scan(
			&out.AccountId, &out.Code, &out.Name, &out.AccountType, &out.Currency, &out.Status,
			&out.DebitTotalMinor, &out.CreditTotalMinor, &out.BalanceMinor,
			&out.Version, &createdAt, &updatedAt,
		)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, public.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	out.CreatedAt = timestamps.FromTime(createdAt)
	out.UpdatedAt = timestamps.FromTime(updatedAt)
	return &out, nil
}
