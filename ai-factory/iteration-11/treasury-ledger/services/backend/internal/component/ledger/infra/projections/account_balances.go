package projections

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/store"

	eventsv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain/events/v1"
	queriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
)

// LedgerProjection maintains ledger.account_balances and ledger.ledger_entries inline.
type LedgerProjection struct{}

// Apply projects a single committed ledger event inside the write transaction.
func (p LedgerProjection) Apply(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent, decoded any) error {
	switch ev := decoded.(type) {
	case eventsv1.AccountOpened:
		_, err := tx.Exec(ctx, `
			INSERT INTO ledger.account_balances (
				account_id, code, name, account_type, currency, balance_cents, opened_at, version
			) VALUES ($1::uuid, $2, $3, $4, $5, 0, $6, $7)
			ON CONFLICT (account_id) DO NOTHING
		`, ev.AccountID.String(), ev.Code, ev.Name, ev.AccountType, ev.Currency, ev.OpenedAt, pe.StreamVersion)
		return err
	case eventsv1.JournalEntryPosted:
		tag, err := tx.Exec(ctx, `
			INSERT INTO ledger.ledger_entries (
				entry_id, transfer_id, debit_account_id, credit_account_id,
				amount_cents, currency, provider_reference, posted_at, version
			) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid, $5, $6, $7, $8, $9)
			ON CONFLICT (transfer_id) DO NOTHING
		`, ev.EntryID.String(), ev.TransferID.String(), ev.DebitAccountID.String(), ev.CreditAccountID.String(),
			ev.AmountCents, ev.Currency, ev.ProviderReference, ev.PostedAt, pe.StreamVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			UPDATE ledger.account_balances
			SET balance_cents = balance_cents - $2
			WHERE account_id = $1::uuid
		`, ev.DebitAccountID.String(), ev.AmountCents); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE ledger.account_balances
			SET balance_cents = balance_cents + $2
			WHERE account_id = $1::uuid
		`, ev.CreditAccountID.String(), ev.AmountCents); err != nil {
			return err
		}
		return nil
	default:
		return nil
	}
}

// Reader executes presentation queries against ledger read models.
type Reader struct {
	pool *pgxpool.Pool
}

// NewReader returns a new ledger query reader.
func NewReader(pool *pgxpool.Pool) *Reader {
	return &Reader{pool: pool}
}

// GetAccount returns a single account view or nil if not found.
func (r *Reader) GetAccount(ctx context.Context, accountID string) (*queriesv1.AccountView, error) {
	var (
		v      queriesv1.AccountView
		opened time.Time
	)
	err := r.pool.QueryRow(ctx, `
		SELECT account_id::text, code, name, account_type, currency, balance_cents, opened_at
		FROM ledger.account_balances
		WHERE account_id = $1::uuid
	`, accountID).Scan(&v.AccountId, &v.Code, &v.Name, &v.AccountType, &v.Currency, &v.BalanceCents, &opened)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("get account %s: %w", accountID, err)
	}
	v.OpenedAt = timestamppb.New(opened.UTC())
	return &v, nil
}

// ListAccounts returns up to limit accounts.
func (r *Reader) ListAccounts(ctx context.Context, limit int32) ([]*queriesv1.AccountView, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT account_id::text, code, name, account_type, currency, balance_cents, opened_at
		FROM ledger.account_balances
		ORDER BY opened_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	var out []*queriesv1.AccountView
	for rows.Next() {
		var (
			v      queriesv1.AccountView
			opened time.Time
		)
		if err := rows.Scan(&v.AccountId, &v.Code, &v.Name, &v.AccountType, &v.Currency, &v.BalanceCents, &opened); err != nil {
			return nil, err
		}
		v.OpenedAt = timestamppb.New(opened.UTC())
		out = append(out, &v)
	}
	return out, rows.Err()
}

// ListLedgerEntries returns journal entries optionally filtered by transfer_id or account_id.
func (r *Reader) ListLedgerEntries(ctx context.Context, transferID, accountID string, limit int32) ([]*queriesv1.LedgerEntryView, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT entry_id::text, transfer_id::text, debit_account_id::text, credit_account_id::text,
		       amount_cents, currency, provider_reference, posted_at
		FROM ledger.ledger_entries
		WHERE ($1 = '' OR transfer_id::text = $1)
		  AND ($2 = '' OR debit_account_id::text = $2 OR credit_account_id::text = $2)
		ORDER BY posted_at DESC
		LIMIT $3
	`, transferID, accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("list ledger entries: %w", err)
	}
	defer rows.Close()

	var out []*queriesv1.LedgerEntryView
	for rows.Next() {
		var (
			v      queriesv1.LedgerEntryView
			posted time.Time
		)
		if err := rows.Scan(&v.EntryId, &v.TransferId, &v.DebitAccountId, &v.CreditAccountId,
			&v.AmountCents, &v.Currency, &v.ProviderReference, &posted); err != nil {
			return nil, err
		}
		v.PostedAt = timestamppb.New(posted.UTC())
		out = append(out, &v)
	}
	return out, rows.Err()
}
