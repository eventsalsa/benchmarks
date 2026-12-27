package cqrs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/domain"
	"github.com/example/treasury-ledger/services/backend/internal/component/ledger/public"
	ledgerqueriesv1 "github.com/example/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
	"github.com/example/treasury-ledger/services/backend/internal/shared/money"
)

const (
	defaultListLimit = 50
	maxListLimit     = 200
)

// QueryHandlers serves read queries over ledger read models using explicit
// read-only transactions scoped to ledger_ro.
type QueryHandlers struct {
	roDB cqrspostgres.TxBeginner
}

// NewQueryHandlers constructs ledger QueryHandlers.
func NewQueryHandlers(roDB cqrspostgres.TxBeginner) (*QueryHandlers, error) {
	if roDB == nil {
		return nil, fmt.Errorf("ledger QueryHandlers: roDB must not be nil")
	}
	return &QueryHandlers{roDB: roDB}, nil
}

// RegisterAll binds all ledger query handlers to bus.
func (h *QueryHandlers) RegisterAll(bus *query.Bus) error {
	if err := query.Register(bus, query.Func[*ledgerqueriesv1.GetAccount, *ledgerqueriesv1.AccountSummary](h.GetAccount)); err != nil {
		return err
	}
	if err := query.Register(bus, query.Func[*ledgerqueriesv1.ListAccounts, *ledgerqueriesv1.ListAccountsResult](h.ListAccounts)); err != nil {
		return err
	}
	if err := query.Register(bus, query.Func[*ledgerqueriesv1.GetAccountBalance, *ledgerqueriesv1.AccountBalance](h.GetAccountBalance)); err != nil {
		return err
	}
	return query.Register(bus, query.Func[*ledgerqueriesv1.ListLedgerEntries, *ledgerqueriesv1.ListLedgerEntriesResult](h.ListLedgerEntries))
}

// GetAccount fetches a single masked AccountSummary by ID.
func (h *QueryHandlers) GetAccount(ctx context.Context, q *ledgerqueriesv1.GetAccount) (*ledgerqueriesv1.AccountSummary, error) {
	if q == nil {
		return nil, public.ErrInvalidAccountRequest
	}
	if _, err := uuid.Parse(q.GetAccountId()); err != nil {
		return nil, public.ErrInvalidAccountRequest
	}
	var out ledgerqueriesv1.AccountSummary
	err := cqrspostgres.InReadTx(ctx, h.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var openedAt, updatedAt time.Time
		scanErr := tx.QueryRow(txCtx, `
			SELECT account_id::text, owner_name, account_number_last4, routing_number_last4,
			       account_type, currency, allow_overdraft, status, freeze_reason,
			       version, opened_at, updated_at
			FROM ledger.account_summaries
			WHERE account_id = $1
		`, q.GetAccountId()).Scan(
			&out.AccountId, &out.OwnerName, &out.AccountNumberLast4, &out.RoutingNumberLast4,
			&out.AccountType, &out.Currency, &out.AllowOverdraft, &out.Status, &out.FreezeReason,
			&out.Version, &openedAt, &updatedAt,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return public.ErrAccountNotFound
		}
		if scanErr != nil {
			return scanErr
		}
		out.OpenedAt = timestamppb.New(openedAt.UTC())
		out.UpdatedAt = timestamppb.New(updatedAt.UTC())
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ListAccounts returns paginated masked account summaries.
func (h *QueryHandlers) ListAccounts(ctx context.Context, q *ledgerqueriesv1.ListAccounts) (*ledgerqueriesv1.ListAccountsResult, error) {
	if q == nil {
		return nil, public.ErrInvalidAccountRequest
	}
	limit := clampLimit(q.GetLimit())
	offset := clampOffset(q.GetOffset())
	status := strings.TrimSpace(q.GetStatus())

	result := &ledgerqueriesv1.ListAccountsResult{}
	err := cqrspostgres.InReadTx(ctx, h.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var (
			rows pgx.Rows
			err  error
		)
		if status != "" {
			if err = tx.QueryRow(txCtx, `SELECT COUNT(*) FROM ledger.account_summaries WHERE status = $1`, status).Scan(&result.Total); err != nil {
				return err
			}
			rows, err = tx.Query(txCtx, `
				SELECT account_id::text, owner_name, account_number_last4, routing_number_last4,
				       account_type, currency, allow_overdraft, status, freeze_reason,
				       version, opened_at, updated_at
				FROM ledger.account_summaries
				WHERE status = $1
				ORDER BY opened_at DESC
				LIMIT $2 OFFSET $3
			`, status, limit, offset)
		} else {
			if err = tx.QueryRow(txCtx, `SELECT COUNT(*) FROM ledger.account_summaries`).Scan(&result.Total); err != nil {
				return err
			}
			rows, err = tx.Query(txCtx, `
				SELECT account_id::text, owner_name, account_number_last4, routing_number_last4,
				       account_type, currency, allow_overdraft, status, freeze_reason,
				       version, opened_at, updated_at
				FROM ledger.account_summaries
				ORDER BY opened_at DESC
				LIMIT $1 OFFSET $2
			`, limit, offset)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var (
				item      ledgerqueriesv1.AccountSummary
				openedAt  time.Time
				updatedAt time.Time
			)
			if err := rows.Scan(
				&item.AccountId, &item.OwnerName, &item.AccountNumberLast4, &item.RoutingNumberLast4,
				&item.AccountType, &item.Currency, &item.AllowOverdraft, &item.Status, &item.FreezeReason,
				&item.Version, &openedAt, &updatedAt,
			); err != nil {
				return err
			}
			item.OpenedAt = timestamppb.New(openedAt.UTC())
			item.UpdatedAt = timestamppb.New(updatedAt.UTC())
			result.Accounts = append(result.Accounts, &item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// GetAccountBalance returns the balance for an account.
func (h *QueryHandlers) GetAccountBalance(ctx context.Context, q *ledgerqueriesv1.GetAccountBalance) (*ledgerqueriesv1.AccountBalance, error) {
	if q == nil {
		return nil, public.ErrInvalidAccountRequest
	}
	if _, err := uuid.Parse(q.GetAccountId()); err != nil {
		return nil, public.ErrInvalidAccountRequest
	}
	var out ledgerqueriesv1.AccountBalance
	err := cqrspostgres.InReadTx(ctx, h.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		var updatedAt time.Time
		scanErr := tx.QueryRow(txCtx, `
			SELECT account_id::text, currency, available_minor, posted_minor, version, updated_at
			FROM ledger.account_balances
			WHERE account_id = $1
		`, q.GetAccountId()).Scan(
			&out.AccountId, &out.Currency, &out.AvailableMinor, &out.PostedMinor, &out.Version, &updatedAt,
		)
		if errors.Is(scanErr, pgx.ErrNoRows) {
			return public.ErrAccountNotFound
		}
		if scanErr != nil {
			return scanErr
		}
		out.UpdatedAt = timestamppb.New(updatedAt.UTC())
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// ListLedgerEntries queries immutable debit/credit ledger rows filtered optionally
// by account_id, transfer_id, currency, entry_type, and RFC 3339 from/to timestamps.
func (h *QueryHandlers) ListLedgerEntries(ctx context.Context, q *ledgerqueriesv1.ListLedgerEntries) (*ledgerqueriesv1.ListLedgerEntriesResult, error) {
	if q == nil {
		return nil, public.ErrInvalidAccountRequest
	}
	limit := clampLimit(q.GetLimit())
	offset := clampOffset(q.GetOffset())

	var where []string
	var args []any
	if accID := strings.TrimSpace(q.GetAccountId()); accID != "" {
		if _, err := uuid.Parse(accID); err != nil {
			return nil, public.ErrInvalidAccountRequest
		}
		args = append(args, accID)
		where = append(where, fmt.Sprintf("account_id = $%d", len(args)))
	}
	if txID := strings.TrimSpace(q.GetTransferId()); txID != "" {
		if _, err := uuid.Parse(txID); err != nil {
			return nil, public.ErrInvalidAccountRequest
		}
		args = append(args, txID)
		where = append(where, fmt.Sprintf("transfer_id = $%d", len(args)))
	}
	if ccy := strings.TrimSpace(q.GetCurrency()); ccy != "" {
		if !money.IsValidCurrency(ccy) {
			return nil, public.ErrInvalidAccountRequest
		}
		args = append(args, ccy)
		where = append(where, fmt.Sprintf("currency = $%d", len(args)))
	}
	if entryType := strings.TrimSpace(q.GetEntryType()); entryType != "" {
		if entryType != domain.EntryTypeSettlement && entryType != domain.EntryTypeReversal {
			return nil, public.ErrInvalidAccountRequest
		}
		args = append(args, entryType)
		where = append(where, fmt.Sprintf("entry_type = $%d", len(args)))
	}
	var (
		hasFrom, hasTo bool
		fromTS, toTS   time.Time
		err            error
	)
	if rawFrom := strings.TrimSpace(q.GetFrom()); rawFrom != "" {
		fromTS, err = time.Parse(time.RFC3339Nano, rawFrom)
		if err != nil {
			return nil, public.ErrInvalidAccountRequest
		}
		hasFrom = true
	}
	if rawTo := strings.TrimSpace(q.GetTo()); rawTo != "" {
		toTS, err = time.Parse(time.RFC3339Nano, rawTo)
		if err != nil {
			return nil, public.ErrInvalidAccountRequest
		}
		hasTo = true
	}
	if hasFrom && hasTo && fromTS.After(toTS) {
		return nil, public.ErrInvalidAccountRequest
	}
	if hasFrom {
		args = append(args, fromTS.UTC())
		where = append(where, fmt.Sprintf("posted_at >= $%d", len(args)))
	}
	if hasTo {
		args = append(args, toTS.UTC())
		where = append(where, fmt.Sprintf("posted_at <= $%d", len(args)))
	}
	whereSQL := ""
	if len(where) > 0 {
		whereSQL = " WHERE " + strings.Join(where, " AND ")
	}

	result := &ledgerqueriesv1.ListLedgerEntriesResult{}
	err = cqrspostgres.InReadTx(ctx, h.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		countSQL := "SELECT COUNT(*) FROM ledger.ledger_entries" + whereSQL
		if scanErr := tx.QueryRow(txCtx, countSQL, args...).Scan(&result.Total); scanErr != nil {
			return scanErr
		}
		queryArgs := append(append([]any(nil), args...), limit, offset)
		selectSQL := fmt.Sprintf(`
			SELECT entry_id::text, journal_entry_id::text, transfer_id::text, account_id::text,
			       direction, amount_minor, currency, provider_ref, entry_type, reversal_reason, posted_at
			FROM ledger.ledger_entries%s
			ORDER BY posted_at DESC, entry_id ASC
			LIMIT $%d OFFSET $%d
		`, whereSQL, len(args)+1, len(args)+2)
		rows, qErr := tx.Query(txCtx, selectSQL, queryArgs...)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()
		for rows.Next() {
			var (
				item           ledgerqueriesv1.LedgerEntry
				reversalReason *string
				postedAt       time.Time
			)
			if scanErr := rows.Scan(
				&item.EntryId, &item.JournalEntryId, &item.TransferId, &item.AccountId,
				&item.Direction, &item.AmountMinor, &item.Currency, &item.ProviderRef,
				&item.EntryType, &reversalReason, &postedAt,
			); scanErr != nil {
				return scanErr
			}
			item.ReversalReason = reversalReason
			item.PostedAt = timestamppb.New(postedAt.UTC())
			result.Entries = append(result.Entries, &item)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func clampLimit(v int32) int {
	if v <= 0 {
		return defaultListLimit
	}
	if v > maxListLimit {
		return maxListLimit
	}
	return int(v)
}

func clampOffset(v int32) int {
	if v < 0 {
		return 0
	}
	return int(v)
}
