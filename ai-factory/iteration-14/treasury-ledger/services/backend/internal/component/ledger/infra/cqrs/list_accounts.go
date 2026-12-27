package cqrs

import (
	"context"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/timestamps"
)

const (
	defaultLedgerLimit = 20
	maxLedgerLimit     = 100
)

var ledgerPSQL = sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

// ListAccountsHandler serves paginated *queriesv1.ListAccounts queries using Squirrel.
type ListAccountsHandler struct {
	roDB cqrspostgres.TxBeginner
}

// NewListAccountsHandler constructs a ListAccountsHandler.
func NewListAccountsHandler(roDB cqrspostgres.TxBeginner) *ListAccountsHandler {
	return &ListAccountsHandler{roDB: roDB}
}

// Handle executes the read-only list query under a RepeatableRead snapshot.
func (h *ListAccountsHandler) Handle(ctx context.Context, q *queriesv1.ListAccounts) (*queriesv1.ListAccountsResponse, error) {
	if q == nil {
		return nil, public.ErrInvalidRequest
	}
	limit := int(q.GetLimit())
	if limit == 0 {
		limit = defaultLedgerLimit
	}
	offset := int(q.GetOffset())
	if limit < 1 || limit > maxLedgerLimit || offset < 0 {
		return nil, public.ErrInvalidRequest
	}

	preds := make(sq.And, 0, 3)
	if s := strings.TrimSpace(q.GetStatus()); s != "" {
		preds = append(preds, sq.Eq{"status": s})
	}
	if c := strings.TrimSpace(q.GetCurrency()); c != "" {
		preds = append(preds, sq.Eq{"currency": c})
	}
	if t := strings.TrimSpace(q.GetAccountType()); t != "" {
		preds = append(preds, sq.Eq{"account_type": t})
	}

	listSQL, listArgs, err := ledgerPSQL.
		Select(
			"account_id", "code", "name", "account_type", "currency", "status",
			"debit_total_minor", "credit_total_minor", "balance_minor",
			"version", "created_at", "updated_at",
		).
		From("ledger.account_balances").
		Where(preds).
		OrderBy("code ASC", "account_id ASC").
		Limit(uint64(limit)).
		Offset(uint64(offset)).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build list accounts SQL: %w", err)
	}

	countSQL, countArgs, err := ledgerPSQL.
		Select("COUNT(*)").
		From("ledger.account_balances").
		Where(preds).
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build count accounts SQL: %w", err)
	}

	resp := &queriesv1.ListAccountsResponse{
		Items: make([]*queriesv1.AccountBalance, 0),
	}
	err = pgx.BeginTxFunc(ctx, h.roDB, pgx.TxOptions{
		AccessMode: pgx.ReadOnly,
		IsoLevel:   pgx.RepeatableRead,
	}, func(tx pgx.Tx) error {
		if cErr := tx.QueryRow(ctx, countSQL, countArgs...).Scan(&resp.Total); cErr != nil {
			return cErr
		}
		rows, qErr := tx.Query(ctx, listSQL, listArgs...)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()
		for rows.Next() {
			var item queriesv1.AccountBalance
			var createdAt, updatedAt time.Time
			if sErr := rows.Scan(
				&item.AccountId, &item.Code, &item.Name, &item.AccountType, &item.Currency, &item.Status,
				&item.DebitTotalMinor, &item.CreditTotalMinor, &item.BalanceMinor,
				&item.Version, &createdAt, &updatedAt,
			); sErr != nil {
				return sErr
			}
			item.CreatedAt = timestamps.FromTime(createdAt)
			item.UpdatedAt = timestamps.FromTime(updatedAt)
			resp.Items = append(resp.Items, &item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}
