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

	"github.com/example/library-loans/services/backend/internal/component/billing/public"
	pubqueries "github.com/example/library-loans/services/backend/internal/component/billing/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/queryutil"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// RegisterQueries registers billing read-side query handlers onto bus.
func RegisterQueries(bus *query.Bus, db schemaiso.TxBeginner) error {
	if err := query.Register(bus, query.Func[*pubqueries.GetFine, *pubqueries.FineView](
		func(ctx context.Context, q *pubqueries.GetFine) (*pubqueries.FineView, error) {
			var view *pubqueries.FineView
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				var v pubqueries.FineView
				var assessedAt time.Time
				var settledAt *time.Time
				err := tx.QueryRow(txCtx, `
					SELECT fine_id, loan_id, patron_id, copy_id, overdue_days, amount_cents,
					       currency, status, waiver_reason, assessed_at, settled_at
					FROM billing.patron_fines
					WHERE fine_id = $1
				`, q.GetFineId()).Scan(
					&v.FineId, &v.LoanId, &v.PatronId, &v.CopyId, &v.OverdueDays,
					&v.AmountCents, &v.Currency, &v.Status, &v.WaiverReason,
					&assessedAt, &settledAt,
				)
				if errors.Is(err, pgx.ErrNoRows) {
					return public.ErrNotFound
				}
				if err != nil {
					return err
				}
				v.AssessedAt = timestamppb.New(assessedAt)
				if settledAt != nil {
					v.SettledAt = timestamppb.New(*settledAt)
				}
				view = &v
				return nil
			})
			return view, err
		},
	)); err != nil {
		return err
	}

	return query.Register(bus, query.Func[*pubqueries.ListFines, *pubqueries.ListFinesResult](
		func(ctx context.Context, q *pubqueries.ListFines) (*pubqueries.ListFinesResult, error) {
			limit, offset := queryutil.NormalizePagination(q.GetLimit(), q.GetOffset())
			psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
			where := sq.And{}
			if pid := q.GetPatronId(); pid != "" {
				where = append(where, sq.Eq{"patron_id": pid})
			}
			if lid := q.GetLoanId(); lid != "" {
				where = append(where, sq.Eq{"loan_id": lid})
			}
			if st := q.GetStatus(); st != "" {
				where = append(where, sq.Eq{"status": st})
			}

			res := &pubqueries.ListFinesResult{}
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				countSQL, countArgs, err := psql.Select("COUNT(*)").From("billing.patron_fines").Where(where).ToSql()
				if err != nil {
					return fmt.Errorf("build count fines query: %w", err)
				}
				if err := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&res.Total); err != nil {
					return err
				}
				listSQL, listArgs, err := psql.
					Select("fine_id", "loan_id", "patron_id", "copy_id", "overdue_days", "amount_cents",
						"currency", "status", "waiver_reason", "assessed_at", "settled_at").
					From("billing.patron_fines").
					Where(where).
					OrderBy("assessed_at DESC", "fine_id ASC").
					Limit(limit).
					Offset(offset).
					ToSql()
				if err != nil {
					return fmt.Errorf("build list fines query: %w", err)
				}
				rows, err := tx.Query(txCtx, listSQL, listArgs...)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var v pubqueries.FineView
					var assessedAt time.Time
					var settledAt *time.Time
					if err := rows.Scan(
						&v.FineId, &v.LoanId, &v.PatronId, &v.CopyId, &v.OverdueDays,
						&v.AmountCents, &v.Currency, &v.Status, &v.WaiverReason,
						&assessedAt, &settledAt,
					); err != nil {
						return err
					}
					v.AssessedAt = timestamppb.New(assessedAt)
					if settledAt != nil {
						v.SettledAt = timestamppb.New(*settledAt)
					}
					res.Items = append(res.Items, &v)
				}
				return rows.Err()
			})
			return res, err
		},
	))
}
