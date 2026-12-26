package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
)

type qryFunc[Q any, R any] func(ctx context.Context, q Q) (R, error)

func (f qryFunc[Q, R]) Handle(ctx context.Context, q Q) (R, error) { return f(ctx, q) }

// RegisterQueryHandlers registers read-only ledger query handlers on bus.
func RegisterQueryHandlers(bus *query.Bus, pool *pgxpool.Pool) error {
	if err := query.Register(bus, qryFunc[*queriesv1.GetAccount, *queriesv1.AccountBalanceView](func(ctx context.Context, q *queriesv1.GetAccount) (*queriesv1.AccountBalanceView, error) {
		var view *queriesv1.AccountBalanceView
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			row := tx.QueryRow(ctx, `
				SELECT account_id, owner_name, currency, account_last4,
				       balance_cents, opened_at, updated_at
				FROM ledger.account_balances
				WHERE account_id = $1`, q.GetAccountId())
			v, err := scanAccount(row)
			if err != nil {
				return err
			}
			view = v
			return nil
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, public.ErrNotFound
			}
			return nil, fmt.Errorf("get account %s: %w", q.GetAccountId(), err)
		}
		return view, nil
	})); err != nil {
		return fmt.Errorf("register GetAccount: %w", err)
	}

	if err := query.Register(bus, qryFunc[*queriesv1.ListAccounts, *queriesv1.AccountBalanceList](func(ctx context.Context, _ *queriesv1.ListAccounts) (*queriesv1.AccountBalanceList, error) {
		var list queriesv1.AccountBalanceList
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `
				SELECT account_id, owner_name, currency, account_last4,
				       balance_cents, opened_at, updated_at
				FROM ledger.account_balances
				ORDER BY opened_at ASC`)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				v, err := scanAccount(rows)
				if err != nil {
					return err
				}
				list.Accounts = append(list.Accounts, v)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, fmt.Errorf("list accounts: %w", err)
		}
		return &list, nil
	})); err != nil {
		return fmt.Errorf("register ListAccounts: %w", err)
	}

	if err := query.Register(bus, qryFunc[*queriesv1.ListLedgerEntries, *queriesv1.LedgerEntryList](func(ctx context.Context, q *queriesv1.ListLedgerEntries) (*queriesv1.LedgerEntryList, error) {
		var list queriesv1.LedgerEntryList
		err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			var (
				rows pgx.Rows
				err  error
			)
			if q.GetAccountId() != "" {
				rows, err = tx.Query(ctx, `
					SELECT entry_id, transfer_id, account_id, direction, amount_cents, currency, posted_at
					FROM ledger.ledger_entries
					WHERE account_id = $1
					ORDER BY posted_at DESC, direction ASC`, q.GetAccountId())
			} else {
				rows, err = tx.Query(ctx, `
					SELECT entry_id, transfer_id, account_id, direction, amount_cents, currency, posted_at
					FROM ledger.ledger_entries
					ORDER BY posted_at DESC, entry_id ASC, direction ASC`)
			}
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var (
					e      queriesv1.LedgerEntryLegView
					posted time.Time
				)
				if err := rows.Scan(&e.EntryId, &e.TransferId, &e.AccountId, &e.Direction, &e.AmountCents, &e.Currency, &posted); err != nil {
					return err
				}
				e.PostedAt = timestamppb.New(posted.UTC())
				list.Entries = append(list.Entries, &e)
			}
			return rows.Err()
		})
		if err != nil {
			return nil, fmt.Errorf("list ledger entries: %w", err)
		}
		return &list, nil
	})); err != nil {
		return fmt.Errorf("register ListLedgerEntries: %w", err)
	}

	return nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanAccount(row scannable) (*queriesv1.AccountBalanceView, error) {
	var (
		v       queriesv1.AccountBalanceView
		opened  time.Time
		updated time.Time
	)
	if err := row.Scan(&v.AccountId, &v.OwnerName, &v.Currency, &v.AccountLast4, &v.BalanceCents, &opened, &updated); err != nil {
		return nil, err
	}
	v.OpenedAt = timestamppb.New(opened.UTC())
	v.UpdatedAt = timestamppb.New(updated.UTC())
	return &v, nil
}
