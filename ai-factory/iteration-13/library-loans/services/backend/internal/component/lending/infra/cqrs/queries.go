package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/lending/public"
	pubqueries "github.com/example/library-loans/services/backend/internal/component/lending/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/queryutil"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// RegisterQueries registers lending read-side query handlers onto bus.
func RegisterQueries(bus *query.Bus, db schemaiso.TxBeginner) error {
	if err := query.Register(bus, query.Func[*pubqueries.GetLoan, *pubqueries.LoanView](
		func(ctx context.Context, q *pubqueries.GetLoan) (*pubqueries.LoanView, error) {
			var view *pubqueries.LoanView
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				var v pubqueries.LoanView
				var checkedOutAt, dueAt time.Time
				var returnedAt *time.Time
				err := tx.QueryRow(txCtx, `
					SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at,
					       returned_at, return_condition, overdue_days, notes
					FROM lending.patron_loans
					WHERE loan_id = $1
				`, q.GetLoanId()).Scan(
					&v.LoanId, &v.PatronId, &v.CopyId, &v.Status, &checkedOutAt, &dueAt,
					&returnedAt, &v.ReturnCondition, &v.OverdueDays, &v.Notes,
				)
				if errors.Is(err, pgx.ErrNoRows) {
					return public.ErrNotFound
				}
				if err != nil {
					return err
				}
				v.CheckedOutAt = timestamppb.New(checkedOutAt)
				v.DueAt = timestamppb.New(dueAt)
				if returnedAt != nil {
					v.ReturnedAt = timestamppb.New(*returnedAt)
				}
				view = &v
				return nil
			})
			return view, err
		},
	)); err != nil {
		return err
	}

	return query.Register(bus, query.Func[*pubqueries.ListLoans, *pubqueries.ListLoansResult](
		func(ctx context.Context, q *pubqueries.ListLoans) (*pubqueries.ListLoansResult, error) {
			limit, offset := queryutil.NormalizePagination(q.GetLimit(), q.GetOffset())
			psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
			where := sq.And{}
			if pid := q.GetPatronId(); pid != "" {
				where = append(where, sq.Eq{"patron_id": pid})
			}
			if cid := q.GetCopyId(); cid != "" {
				where = append(where, sq.Eq{"copy_id": cid})
			}
			if st := q.GetStatus(); st != "" {
				where = append(where, sq.Eq{"status": st})
			}

			res := &pubqueries.ListLoansResult{}
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				countSQL, countArgs, err := psql.Select("COUNT(*)").From("lending.patron_loans").Where(where).ToSql()
				if err != nil {
					return fmt.Errorf("build count loans query: %w", err)
				}
				if err := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&res.Total); err != nil {
					return err
				}
				listSQL, listArgs, err := psql.
					Select("loan_id", "patron_id", "copy_id", "status", "checked_out_at", "due_at",
						"returned_at", "return_condition", "overdue_days", "notes").
					From("lending.patron_loans").
					Where(where).
					OrderBy("checked_out_at DESC", "loan_id ASC").
					Limit(limit).
					Offset(offset).
					ToSql()
				if err != nil {
					return fmt.Errorf("build list loans query: %w", err)
				}
				rows, err := tx.Query(txCtx, listSQL, listArgs...)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var v pubqueries.LoanView
					var checkedOutAt, dueAt time.Time
					var returnedAt *time.Time
					if err := rows.Scan(
						&v.LoanId, &v.PatronId, &v.CopyId, &v.Status, &checkedOutAt, &dueAt,
						&returnedAt, &v.ReturnCondition, &v.OverdueDays, &v.Notes,
					); err != nil {
						return err
					}
					v.CheckedOutAt = timestamppb.New(checkedOutAt)
					v.DueAt = timestamppb.New(dueAt)
					if returnedAt != nil {
						v.ReturnedAt = timestamppb.New(*returnedAt)
					}
					res.Items = append(res.Items, &v)
				}
				return rows.Err()
			})
			return res, err
		},
	))
}
