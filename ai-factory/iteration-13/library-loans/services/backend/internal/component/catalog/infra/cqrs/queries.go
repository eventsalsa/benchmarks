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

	"github.com/example/library-loans/services/backend/internal/component/catalog/public"
	pubqueries "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/queryutil"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// RegisterQueries registers all catalog read-side query handlers onto bus.
func RegisterQueries(bus *query.Bus, db schemaiso.TxBeginner) error {
	if err := query.Register(bus, query.Func[*pubqueries.GetBook, *pubqueries.BookView](
		func(ctx context.Context, q *pubqueries.GetBook) (*pubqueries.BookView, error) {
			var view *pubqueries.BookView
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				var v pubqueries.BookView
				var addedAt, updAt time.Time
				err := tx.QueryRow(txCtx, `
					SELECT book_id, isbn, title, author, published_year, added_at, updated_at
					FROM catalog.book_catalog
					WHERE book_id = $1
				`, q.GetBookId()).Scan(&v.BookId, &v.Isbn, &v.Title, &v.Author, &v.PublishedYear, &addedAt, &updAt)
				if errors.Is(err, pgx.ErrNoRows) {
					return public.ErrNotFound
				}
				if err != nil {
					return err
				}
				v.AddedAt = timestamppb.New(addedAt)
				v.UpdatedAt = timestamppb.New(updAt)
				view = &v
				return nil
			})
			return view, err
		},
	)); err != nil {
		return err
	}

	if err := query.Register(bus, query.Func[*pubqueries.ListBooks, *pubqueries.ListBooksResult](
		func(ctx context.Context, q *pubqueries.ListBooks) (*pubqueries.ListBooksResult, error) {
			limit, offset := queryutil.NormalizePagination(q.GetLimit(), q.GetOffset())
			psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
			where := sq.And{}
			if search := q.GetSearch(); search != "" {
				pat := "%" + queryutil.EscapeLikePattern(search) + "%"
				where = append(where, sq.Or{
					sq.Expr(`title ILIKE ? ESCAPE '\'`, pat),
					sq.Expr(`author ILIKE ? ESCAPE '\'`, pat),
					sq.Expr(`isbn ILIKE ? ESCAPE '\'`, pat),
				})
			}

			res := &pubqueries.ListBooksResult{}
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				countSQL, countArgs, err := psql.Select("COUNT(*)").From("catalog.book_catalog").Where(where).ToSql()
				if err != nil {
					return fmt.Errorf("build count books query: %w", err)
				}
				if err := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&res.Total); err != nil {
					return err
				}
				listSQL, listArgs, err := psql.
					Select("book_id", "isbn", "title", "author", "published_year", "added_at", "updated_at").
					From("catalog.book_catalog").
					Where(where).
					OrderBy("added_at DESC", "book_id ASC").
					Limit(limit).
					Offset(offset).
					ToSql()
				if err != nil {
					return fmt.Errorf("build list books query: %w", err)
				}
				rows, err := tx.Query(txCtx, listSQL, listArgs...)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var v pubqueries.BookView
					var addedAt, updAt time.Time
					if err := rows.Scan(&v.BookId, &v.Isbn, &v.Title, &v.Author, &v.PublishedYear, &addedAt, &updAt); err != nil {
						return err
					}
					v.AddedAt = timestamppb.New(addedAt)
					v.UpdatedAt = timestamppb.New(updAt)
					res.Items = append(res.Items, &v)
				}
				return rows.Err()
			})
			return res, err
		},
	)); err != nil {
		return err
	}

	if err := query.Register(bus, query.Func[*pubqueries.GetCopy, *pubqueries.CopyView](
		func(ctx context.Context, q *pubqueries.GetCopy) (*pubqueries.CopyView, error) {
			var view *pubqueries.CopyView
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				var v pubqueries.CopyView
				var addedAt, updAt time.Time
				err := tx.QueryRow(txCtx, `
					SELECT copy_id, book_id, barcode, status, status_reason, active_loan_id, added_at, updated_at
					FROM catalog.copy_inventory
					WHERE copy_id = $1
				`, q.GetCopyId()).Scan(
					&v.CopyId, &v.BookId, &v.Barcode, &v.Status,
					&v.StatusReason, &v.ActiveLoanId, &addedAt, &updAt,
				)
				if errors.Is(err, pgx.ErrNoRows) {
					return public.ErrNotFound
				}
				if err != nil {
					return err
				}
				v.AddedAt = timestamppb.New(addedAt)
				v.UpdatedAt = timestamppb.New(updAt)
				view = &v
				return nil
			})
			return view, err
		},
	)); err != nil {
		return err
	}

	return query.Register(bus, query.Func[*pubqueries.ListCopies, *pubqueries.ListCopiesResult](
		func(ctx context.Context, q *pubqueries.ListCopies) (*pubqueries.ListCopiesResult, error) {
			limit, offset := queryutil.NormalizePagination(q.GetLimit(), q.GetOffset())
			psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)
			where := sq.And{}
			if bookID := q.GetBookId(); bookID != "" {
				where = append(where, sq.Eq{"book_id": bookID})
			}
			if status := q.GetStatus(); status != "" {
				where = append(where, sq.Eq{"status": status})
			}

			res := &pubqueries.ListCopiesResult{}
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				countSQL, countArgs, err := psql.Select("COUNT(*)").From("catalog.copy_inventory").Where(where).ToSql()
				if err != nil {
					return fmt.Errorf("build count copies query: %w", err)
				}
				if err := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&res.Total); err != nil {
					return err
				}
				listSQL, listArgs, err := psql.
					Select("copy_id", "book_id", "barcode", "status", "status_reason", "active_loan_id", "added_at", "updated_at").
					From("catalog.copy_inventory").
					Where(where).
					OrderBy("added_at DESC", "copy_id ASC").
					Limit(limit).
					Offset(offset).
					ToSql()
				if err != nil {
					return fmt.Errorf("build list copies query: %w", err)
				}
				rows, err := tx.Query(txCtx, listSQL, listArgs...)
				if err != nil {
					return err
				}
				defer rows.Close()
				for rows.Next() {
					var v pubqueries.CopyView
					var addedAt, updAt time.Time
					if err := rows.Scan(
						&v.CopyId, &v.BookId, &v.Barcode, &v.Status,
						&v.StatusReason, &v.ActiveLoanId, &addedAt, &updAt,
					); err != nil {
						return err
					}
					v.AddedAt = timestamppb.New(addedAt)
					v.UpdatedAt = timestamppb.New(updAt)
					res.Items = append(res.Items, &v)
				}
				return rows.Err()
			})
			return res, err
		},
	))
}
