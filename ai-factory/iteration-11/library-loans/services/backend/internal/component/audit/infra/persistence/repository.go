package persistence

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/library-loans/services/backend/internal/component/audit/public"
)

type AuditRepository struct {
	pool *pgxpool.Pool
}

func NewAuditRepository(pool *pgxpool.Pool) *AuditRepository {
	return &AuditRepository{pool: pool}
}

func (r *AuditRepository) record(ctx context.Context, auditID, sourceEventID, eventType, loanID, patronID, copyID, condition string, daysOverdue, amountCents int64, currency string, occurredAt time.Time) error {
	if auditID == "" {
		auditID = uuid.NewString()
	}
	if occurredAt.IsZero() {
		occurredAt = time.Now().UTC()
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			INSERT INTO audit.audit_records
				(audit_id, source_event_id, event_type, loan_id, patron_id, copy_id, condition, days_overdue, amount_cents, currency, version, occurred_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 1, $11)
			ON CONFLICT (source_event_id, event_type) DO NOTHING
		`, auditID, sourceEventID, eventType, loanID, patronID, copyID, condition, daysOverdue, amountCents, currency, occurredAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO audit.audit_log
				(audit_id, source_event_id, event_type, loan_id, patron_id, copy_id, condition, days_overdue, amount_cents, currency, occurred_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		`, auditID, sourceEventID, eventType, loanID, patronID, copyID, condition, daysOverdue, amountCents, currency, occurredAt)
		return err
	})
}

func (r *AuditRepository) RecordCheckout(ctx context.Context, cmd public.RecordCheckoutAudit) error {
	return r.record(ctx, cmd.AuditID, cmd.SourceEventID, "CheckoutAuditRecorded", cmd.LoanID, cmd.PatronID, cmd.CopyID, "", 0, 0, "", cmd.OccurredAt)
}

func (r *AuditRepository) RecordReturn(ctx context.Context, cmd public.RecordReturnAudit) error {
	return r.record(ctx, cmd.AuditID, cmd.SourceEventID, "ReturnAuditRecorded", cmd.LoanID, cmd.PatronID, cmd.CopyID, cmd.Condition, 0, 0, "", cmd.OccurredAt)
}

func (r *AuditRepository) RecordLateFee(ctx context.Context, cmd public.RecordLateFeeAudit) error {
	return r.record(ctx, cmd.AuditID, cmd.SourceEventID, "LateFeeAuditRecorded", cmd.LoanID, cmd.PatronID, cmd.CopyID, "", cmd.DaysOverdue, cmd.AmountCents, cmd.Currency, cmd.OccurredAt)
}

func (r *AuditRepository) List(ctx context.Context, q public.ListAuditRecords) ([]public.AuditRecordView, error) {
	var out []public.AuditRecordView
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var conds []string
		var args []any
		add := func(col, val string) {
			if val == "" {
				return
			}
			args = append(args, val)
			conds = append(conds, fmt.Sprintf("%s = $%d", col, len(args)))
		}
		add("loan_id", q.LoanID)
		add("patron_id", q.PatronID)
		add("copy_id", q.CopyID)
		add("event_type", q.EventType)

		query := `SELECT audit_id, source_event_id, event_type, loan_id, patron_id, copy_id, condition, days_overdue, amount_cents, currency, occurred_at FROM audit.audit_log`
		if len(conds) > 0 {
			query += " WHERE " + strings.Join(conds, " AND ")
		}
		query += " ORDER BY occurred_at ASC"

		rows, err := tx.Query(ctx, query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v public.AuditRecordView
			if err := rows.Scan(&v.AuditID, &v.SourceEventID, &v.EventType, &v.LoanID, &v.PatronID, &v.CopyID, &v.Condition, &v.DaysOverdue, &v.AmountCents, &v.Currency, &v.OccurredAt); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	if out == nil {
		out = []public.AuditRecordView{}
	}
	return out, err
}
