package persistence

import (
	"context"
	"errors"
	"fmt"

	"eventsalsa.dev/cqrs/persistence"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	events "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
	catalogqueriesv1 "github.com/example/library-loans/services/backend/internal/component/catalog/public/queries/v1"
)

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) BookAdapter() persistence.Adapter[domain.Book, any] {
	return persistence.NewAdapter(
		func(ctx context.Context, id string, decide func(state domain.Book) ([]any, error)) error {
			return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
				var (
					b       domain.Book
					version int64
				)
				err := tx.QueryRow(ctx, `
					SELECT book_id, isbn, title, author, version
					FROM catalog.books WHERE book_id = $1 FOR UPDATE
				`, id).Scan(&b.ID, &b.ISBN, &b.Title, &b.Author, &version)
				if errors.Is(err, pgx.ErrNoRows) {
					b = domain.InitialBook(id)
					version = 0
				} else if err != nil {
					return err
				}
				b.Version = version

				emitted, err := decide(b)
				if err != nil {
					return err
				}
				if len(emitted) == 0 {
					return nil
				}
				next := b
				for _, ev := range emitted {
					next = domain.EvolveBook(next, ev)
				}
				for _, ev := range emitted {
					if e, ok := ev.(events.BookAdded); ok {
						_, err := tx.Exec(ctx, `
							INSERT INTO catalog.books (book_id, isbn, title, author, version)
							VALUES ($1, $2, $3, $4, $5)
						`, e.BookID, e.ISBN, e.Title, e.Author, next.Version)
						if err != nil {
							if isUniqueViolation(err) {
								return domain.ErrISBNAlreadyExists
							}
							return fmt.Errorf("insert book: %w", err)
						}
					}
				}
				return nil
			})
		},
	)
}

func (r *Repo) CopyAdapter() persistence.Adapter[domain.Copy, any] {
	return persistence.NewAdapter(
		func(ctx context.Context, id string, decide func(state domain.Copy) ([]any, error)) error {
			return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
				var (
					c       domain.Copy
					status  string
					version int64
				)
				err := tx.QueryRow(ctx, `
					SELECT copy_id, book_id, barcode, status, quarantine_reason, version
					FROM catalog.copies WHERE copy_id = $1 FOR UPDATE
				`, id).Scan(&c.ID, &c.BookID, &c.Barcode, &status, &c.QuarantineReason, &version)
				if errors.Is(err, pgx.ErrNoRows) {
					c = domain.InitialCopy(id)
					version = 0
				} else if err != nil {
					return err
				} else {
					c.Status = domain.CopyStatus(status)
					c.Version = version
				}

				emitted, err := decide(c)
				if err != nil {
					return err
				}
				if len(emitted) == 0 {
					return nil
				}
				next := c
				for _, ev := range emitted {
					next = domain.EvolveCopy(next, ev)
				}
				expectedVersion := version
				for _, ev := range emitted {
					if err := r.applyCopyEventTx(ctx, tx, expectedVersion, next, ev); err != nil {
						return err
					}
					expectedVersion++
				}
				return nil
			})
		},
	)
}

func (r *Repo) applyCopyEventTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, next domain.Copy, ev any) error {
	switch e := ev.(type) {
	case events.CopyAdded:
		var isbn, title, author string
		err := tx.QueryRow(ctx, `SELECT isbn, title, author FROM catalog.books WHERE book_id = $1`, e.BookID).
			Scan(&isbn, &title, &author)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrBookNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO catalog.copies (copy_id, book_id, barcode, status, quarantine_reason, version)
			VALUES ($1, $2, $3, $4, '', $5)
		`, e.CopyID, e.BookID, e.Barcode, string(domain.CopyStatusAvailable), next.Version)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrBarcodeAlreadyExist
			}
			return fmt.Errorf("insert copy: %w", err)
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO catalog.catalog_inventory (copy_id, book_id, isbn, title, author, barcode, status, quarantine_reason)
			VALUES ($1, $2, $3, $4, $5, $6, $7, '')
		`, e.CopyID, e.BookID, isbn, title, author, e.Barcode, string(domain.CopyStatusAvailable))
		return err

	case events.CopyCheckedOut, events.CopyRestocked, events.CopyQuarantined, events.CopyRetired:
		tag, err := tx.Exec(ctx, `
			UPDATE catalog.copies
			SET status = $2, quarantine_reason = $3, version = $4
			WHERE copy_id = $1 AND version = $5
		`, next.ID, string(next.Status), next.QuarantineReason, next.Version, expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		_, err = tx.Exec(ctx, `
			UPDATE catalog.catalog_inventory
			SET status = $2, quarantine_reason = $3
			WHERE copy_id = $1
		`, next.ID, string(next.Status), next.QuarantineReason)
		return err
	default:
		return fmt.Errorf("unsupported catalog copy event %T", ev)
	}
}

func (r *Repo) GetBook(ctx context.Context, bookID string) (*catalogqueriesv1.BookView, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var b catalogqueriesv1.BookView
	err = tx.QueryRow(ctx, `SELECT book_id, isbn, title, author FROM catalog.books WHERE book_id = $1`, bookID).
		Scan(&b.BookId, &b.Isbn, &b.Title, &b.Author)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrBookNotFound
	}
	return &b, err
}

func (r *Repo) ListBooks(ctx context.Context) (*catalogqueriesv1.BookList, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `SELECT book_id, isbn, title, author FROM catalog.books ORDER BY title, isbn`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := &catalogqueriesv1.BookList{}
	for rows.Next() {
		var b catalogqueriesv1.BookView
		if err := rows.Scan(&b.BookId, &b.Isbn, &b.Title, &b.Author); err != nil {
			return nil, err
		}
		list.Books = append(list.Books, &b)
	}
	return list, rows.Err()
}

func (r *Repo) GetCopy(ctx context.Context, copyID string) (*catalogqueriesv1.CopyView, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var c catalogqueriesv1.CopyView
	err = tx.QueryRow(ctx, `
		SELECT copy_id, book_id, barcode, status, quarantine_reason
		FROM catalog.catalog_inventory WHERE copy_id = $1
	`, copyID).Scan(&c.CopyId, &c.BookId, &c.Barcode, &c.Status, &c.QuarantineReason)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrCopyNotFound
	}
	return &c, err
}

func (r *Repo) ListCopies(ctx context.Context, bookID string) (*catalogqueriesv1.CopyList, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT copy_id, book_id, barcode, status, quarantine_reason
		FROM catalog.catalog_inventory WHERE book_id = $1 ORDER BY barcode
	`, bookID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := &catalogqueriesv1.CopyList{}
	for rows.Next() {
		var c catalogqueriesv1.CopyView
		if err := rows.Scan(&c.CopyId, &c.BookId, &c.Barcode, &c.Status, &c.QuarantineReason); err != nil {
			return nil, err
		}
		list.Copies = append(list.Copies, &c)
	}
	return list, rows.Err()
}
