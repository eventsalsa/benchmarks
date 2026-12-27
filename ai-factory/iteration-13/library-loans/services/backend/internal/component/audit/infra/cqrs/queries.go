package cqrs

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	pubqueries "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/queryutil"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// RegisterQueries registers audit read-side query handlers onto bus.
func RegisterQueries(bus *query.Bus, db schemaiso.TxBeginner) error {
	return query.Register(bus, query.Func[*pubqueries.ListReturnAuditLogs, *pubqueries.ListReturnAuditLogsResult](
		func(ctx context.Context, q *pubqueries.ListReturnAuditLogs) (*pubqueries.ListReturnAuditLogsResult, error) {
			limit, offset := queryutil.NormalizePagination(q.GetLimit(), q.GetOffset())
			psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
			where := sq.And{}
			if lid := q.GetLoanId(); lid != "" {
				where = append(where, sq.Eq{"loan_id": lid})
			}
			if pid := q.GetPatronId(); pid != "" {
				where = append(where, sq.Eq{"patron_id": pid})
			}
			if cid := q.GetCopyId(); cid != "" {
				where = append(where, sq.Eq{"copy_id": cid})
			}

			res := &pubqueries.ListReturnAuditLogsResult{}
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				countSQL, countArgs, err := psql.Select("COUNT(*)").From("audit.return_audit_log").Where(where).ToSql()
				if err != nil {
					return fmt.Errorf("build count audit query: %w", err)
				}
				if err := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&res.Total); err != nil {
					return err
				}
				listSQL, listArgs, err := psql.
					Select("audit_id", "loan_id", "patron_id", "copy_id", "condition",
						"overdue_days", "returned_at", "due_at", "recorded_at").
					From("audit.return_audit_log").
					Where(where).
					OrderBy("recorded_at DESC", "audit_id ASC").
					Limit(limit).
					Offset(offset).
					ToSql()
				if err != nil {
					return fmt.Errorf("build list audit query: %w", err)
				}
				rows, err := tx.Query(txCtx, listSQL, listArgs...)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var v pubqueries.ReturnAuditView
					var retAt, dueAt, recAt time.Time
					if err := rows.Scan(
						&v.AuditId, &v.LoanId, &v.PatronId, &v.CopyId, &v.Condition,
						&v.OverdueDays, &retAt, &dueAt, &recAt,
					); err != nil {
						return err
					}
					v.ReturnedAt = timestamppb.New(retAt)
					v.DueAt = timestamppb.New(dueAt)
					v.RecordedAt = timestamppb.New(recAt)
					res.Items = append(res.Items, &v)
				}
				return rows.Err()
			})
			return res, err
		},
	))
}
