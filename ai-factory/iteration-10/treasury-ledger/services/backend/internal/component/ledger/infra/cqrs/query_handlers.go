package cqrs

import (
	"context"
	"fmt"
	"strings"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/cqrs/query"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	qv1 "github.com/eventsalsa/treasury-ledger/services/backend/internal/component/ledger/public/queries/v1"
)

type LedgerQueryHandlers struct {
	pool *pgxpool.Pool
}

func NewLedgerQueryHandlers(pool *pgxpool.Pool) *LedgerQueryHandlers {
	return &LedgerQueryHandlers{pool: pool}
}

type qryFunc[Q any, R any] func(ctx context.Context, q Q) (R, error)

func (f qryFunc[Q, R]) Handle(ctx context.Context, q Q) (R, error) { return f(ctx, q) }

func RegisterQueryHandlers(bus *query.Bus, h *LedgerQueryHandlers) error {
	if err := query.Register(bus, qryFunc[qv1.GetAccountBalances, []qv1.AccountBalance](h.handleGetAccountBalances)); err != nil {
		return err
	}
	if err := query.Register(bus, qryFunc[qv1.ListJournalEntries, []qv1.JournalEntrySummary](h.handleListJournalEntries)); err != nil {
		return err
	}
	return query.Register(bus, qryFunc[qv1.ListComplianceReviews, []qv1.ComplianceReviewSummary](h.handleListComplianceReviews))
}

func (h *LedgerQueryHandlers) handleGetAccountBalances(ctx context.Context, q qv1.GetAccountBalances) ([]qv1.AccountBalance, error) {
	out := make([]qv1.AccountBalance, 0)
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT account_id, currency, total_debited_minor, total_credited_minor, net_balance_minor, updated_at
			FROM ledger.account_balances
			WHERE account_id = $1
			ORDER BY currency ASC
		`, strings.TrimSpace(q.AccountID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b qv1.AccountBalance
			if err := rows.Scan(&b.AccountID, &b.Currency, &b.TotalDebitedMinor, &b.TotalCreditedMinor, &b.NetBalanceMinor, &b.UpdatedAt); err != nil {
				return err
			}
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, err
}

func (h *LedgerQueryHandlers) handleListJournalEntries(ctx context.Context, q qv1.ListJournalEntries) ([]qv1.JournalEntrySummary, error) {
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	var args []any
	conds := []string{"1=1"}
	if tid := strings.TrimSpace(q.TransferID); tid != "" {
		args = append(args, tid)
		conds = append(conds, fmt.Sprintf("transfer_id = $%d", len(args)))
	}
	if acct := strings.TrimSpace(q.AccountID); acct != "" {
		args = append(args, acct)
		n := len(args)
		conds = append(conds, fmt.Sprintf("(source_account_id = $%d OR destination_account_id = $%d)", n, n))
	}
	args = append(args, limit)
	sqlQuery := fmt.Sprintf(`
		SELECT entry_id, transfer_id, source_account_id, destination_account_id,
		       amount_minor, currency, provider_reference, status, reversal_reason,
		       posted_at, reversed_at, updated_at
		FROM ledger.journal_entries
		WHERE %s
		ORDER BY posted_at DESC
		LIMIT $%d
	`, strings.Join(conds, " AND "), len(args))

	out := make([]qv1.JournalEntrySummary, 0)
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sqlQuery, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e qv1.JournalEntrySummary
			if err := rows.Scan(
				&e.EntryID, &e.TransferID, &e.SourceAccountID, &e.DestinationAccountID,
				&e.AmountMinor, &e.Currency, &e.ProviderReference, &e.Status, &e.ReversalReason,
				&e.PostedAt, &e.ReversedAt, &e.UpdatedAt,
			); err != nil {
				return err
			}
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}

func (h *LedgerQueryHandlers) handleListComplianceReviews(ctx context.Context, q qv1.ListComplianceReviews) ([]qv1.ComplianceReviewSummary, error) {
	limit := q.Limit
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	var args []any
	conds := []string{"1=1"}
	if tid := strings.TrimSpace(q.TransferID); tid != "" {
		args = append(args, tid)
		conds = append(conds, fmt.Sprintf("transfer_id = $%d", len(args)))
	}
	if st := strings.TrimSpace(q.Status); st != "" {
		args = append(args, st)
		conds = append(conds, fmt.Sprintf("status = $%d", len(args)))
	}
	args = append(args, limit)
	sqlQuery := fmt.Sprintf(`
		SELECT entry_id, transfer_id, amount_minor, currency, settlement_rail,
		       settlement_batch_id, status, decision_notes, requested_at, completed_at, updated_at
		FROM ledger.compliance_reviews
		WHERE %s
		ORDER BY requested_at DESC
		LIMIT $%d
	`, strings.Join(conds, " AND "), len(args))

	out := make([]qv1.ComplianceReviewSummary, 0)
	err := cqrspostgres.InReadTx(ctx, h.pool, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sqlQuery, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r qv1.ComplianceReviewSummary
			if err := rows.Scan(
				&r.EntryID, &r.TransferID, &r.AmountMinor, &r.Currency, &r.SettlementRail,
				&r.SettlementBatchID, &r.Status, &r.DecisionNotes, &r.RequestedAt, &r.CompletedAt, &r.UpdatedAt,
			); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}
