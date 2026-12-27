package persistence

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/shared/schemaiso"
)

// AuditFilter holds optional filters for listing audit records.
type AuditFilter struct {
	PatronID *string
	CopyID   *string
	LoanID   *string
	Action   *string
	Limit    int
	Offset   int
}

// QueryStore serves read-only queries against audit.audit_records.
type QueryStore struct {
	roDB schemaiso.TxBeginner
}

// NewQueryStore returns a read-only audit QueryStore.
func NewQueryStore(roDB schemaiso.TxBeginner) *QueryStore {
	return &QueryStore{roDB: roDB}
}

// ListAuditRecords queries immutable audit records using parameterized Squirrel predicates.
func (q *QueryStore) ListAuditRecords(ctx context.Context, filter AuditFilter) ([]AuditRecordRow, int, error) {
	limit := filter.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := filter.Offset
	if offset < 0 {
		offset = 0
	}

	psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
	pred := sq.And{}
	if filter.PatronID != nil && *filter.PatronID != "" {
		pred = append(pred, sq.Eq{"patron_id": *filter.PatronID})
	}
	if filter.CopyID != nil && *filter.CopyID != "" {
		pred = append(pred, sq.Eq{"copy_id": *filter.CopyID})
	}
	if filter.LoanID != nil && *filter.LoanID != "" {
		pred = append(pred, sq.Eq{"loan_id": *filter.LoanID})
	}
	if filter.Action != nil && *filter.Action != "" {
		pred = append(pred, sq.Eq{"action": *filter.Action})
	}

	countSQL, countArgs, err := psql.Select("COUNT(*)").From("audit.audit_records").Where(pred).ToSql()
	if err != nil {
		return nil, 0, err
	}
	listSQL, listArgs, err := psql.Select(
		"record_id", "action", "loan_id", "patron_id", "copy_id", "damaged", "overdue_days", "occurred_at",
	).
		From("audit.audit_records").
		Where(pred).
		OrderBy("occurred_at DESC", "record_id ASC").
		Limit(uint64(limit)).   //nolint:gosec // validated positive above
		Offset(uint64(offset)). //nolint:gosec // validated non-negative above
		ToSql()
	if err != nil {
		return nil, 0, err
	}

	var rows []AuditRecordRow
	var total int
	err = schemaiso.InReadTx(ctx, q.roDB, func(txCtx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&total); err != nil {
			return err
		}
		dbRows, err := tx.Query(txCtx, listSQL, listArgs...)
		if err != nil {
			return err
		}
		defer dbRows.Close()
		for dbRows.Next() {
			var r AuditRecordRow
			if scanErr := dbRows.Scan(
				&r.RecordID, &r.Action, &r.LoanID, &r.PatronID, &r.CopyID,
				&r.Damaged, &r.OverdueDays, &r.OccurredAt,
			); scanErr != nil {
				return scanErr
			}
			rows = append(rows, r)
		}
		return dbRows.Err()
	})
	return rows, total, err
}
