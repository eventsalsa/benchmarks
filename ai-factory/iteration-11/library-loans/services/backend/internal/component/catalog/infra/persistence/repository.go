package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/catalog/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/catalog/public"
)

type OutboxPublishFunc func(ctx context.Context, tx pgx.Tx, topic, bc, msgType, eventID string, payload any) error

type CatalogRepository struct {
	pool   *pgxpool.Pool
	outbox OutboxPublishFunc
}

func NewCatalogRepository(pool *pgxpool.Pool, outbox OutboxPublishFunc) *CatalogRepository {
	return &CatalogRepository{pool: pool, outbox: outbox}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *CatalogRepository) RegisterBook(ctx context.Context, cmd public.RegisterBook) error {
	now := time.Now().UTC()
	bookID := cmd.BookID
	if bookID == "" {
		bookID = uuid.NewString()
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		events, err := domain.RegisterBook(domain.InitialBook(bookID), cmd.ISBN, cmd.Title, cmd.Author, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.BookRegistered)
		_, err = tx.Exec(ctx, `
			INSERT INTO catalog.books (book_id, isbn, title, author, version, registered_at)
			VALUES ($1, $2, $3, $4, 1, $5)
		`, ev.BookID, ev.ISBN, ev.Title, ev.Author, ev.RegisteredAt)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrDuplicateISBN
			}
			return err
		}
		return nil
	})
}

func (r *CatalogRepository) AddCopy(ctx context.Context, cmd public.AddCopy) error {
	now := time.Now().UTC()
	copyID := cmd.CopyID
	if copyID == "" {
		copyID = uuid.NewString()
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var isbn, title, author string
		if err := tx.QueryRow(ctx, `SELECT isbn, title, author FROM catalog.books WHERE book_id = $1`, cmd.BookID).Scan(&isbn, &title, &author); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return domain.ErrBookNotFound
			}
			return err
		}
		events, err := domain.AddCopy(domain.InitialCopy(copyID), cmd.BookID, cmd.Barcode, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.CopyAdded)

		_, err = tx.Exec(ctx, `
			INSERT INTO catalog.copies (copy_id, book_id, barcode, status, reason, version, added_at, updated_at)
			VALUES ($1, $2, $3, 'available', '', 1, $4, $4)
		`, ev.CopyID, ev.BookID, ev.Barcode, ev.AddedAt)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrDuplicateBarcode
			}
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO catalog.catalog_inventory (copy_id, book_id, isbn, title, author, barcode, status, reason, added_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, 'available', '', $7, $7)
		`, ev.CopyID, ev.BookID, isbn, title, author, ev.Barcode, ev.AddedAt)
		if err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicCopyAdded, "catalog", "CopyAdded", uuid.NewString(), public.CopyStatusContract{
				CopyID:     ev.CopyID,
				Status:     string(domain.CopyAvailable),
				OccurredAt: ev.AddedAt,
			})
		}
		return nil
	})
}

func (r *CatalogRepository) loadCopyForUpdate(ctx context.Context, tx pgx.Tx, copyID string) (domain.Copy, error) {
	var c domain.Copy
	var status string
	err := tx.QueryRow(ctx, `
		SELECT copy_id, book_id, barcode, status, reason, version, added_at, updated_at
		FROM catalog.copies
		WHERE copy_id = $1
		FOR UPDATE
	`, copyID).Scan(&c.ID, &c.BookID, &c.Barcode, &status, &c.Reason, &c.Version, &c.AddedAt, &c.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.InitialCopy(copyID), nil
		}
		return domain.Copy{}, err
	}
	c.Status = domain.CopyStatus(status)
	return c, nil
}

func (r *CatalogRepository) updateCopyStatus(ctx context.Context, tx pgx.Tx, c domain.Copy, newStatus domain.CopyStatus, reason string, at time.Time) error {
	tag, err := tx.Exec(ctx, `
		UPDATE catalog.copies
		SET status = $2, reason = $3, version = version + 1, updated_at = $4
		WHERE copy_id = $1 AND version = $5
	`, c.ID, string(newStatus), reason, at, c.Version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrCopyNotFound
	}
	_, err = tx.Exec(ctx, `
		UPDATE catalog.catalog_inventory
		SET status = $2, reason = $3, updated_at = $4
		WHERE copy_id = $1
	`, c.ID, string(newStatus), reason, at)
	return err
}

func (r *CatalogRepository) MarkCheckedOut(ctx context.Context, cmd public.MarkCopyCheckedOut) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		c, err := r.loadCopyForUpdate(ctx, tx, cmd.CopyID)
		if err != nil {
			return err
		}
		events, err := domain.MarkCheckedOut(c, cmd.LoanID, now)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			return nil
		}
		ev := events[0].(eventsv1.CopyCheckedOut)
		return r.updateCopyStatus(ctx, tx, c, domain.CopyCheckedOut, "", ev.CheckedOutAt)
	})
}

func (r *CatalogRepository) Restock(ctx context.Context, cmd public.RestockCopy) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		c, err := r.loadCopyForUpdate(ctx, tx, cmd.CopyID)
		if err != nil {
			return err
		}
		events, err := domain.Restock(c, cmd.LoanID, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.CopyRestocked)
		if err := r.updateCopyStatus(ctx, tx, c, domain.CopyAvailable, "", ev.RestockedAt); err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicCopyRestocked, "catalog", "CopyRestocked", uuid.NewString(), public.CopyStatusContract{
				CopyID:     ev.CopyID,
				Status:     string(domain.CopyAvailable),
				OccurredAt: ev.RestockedAt,
			})
		}
		return nil
	})
}

func (r *CatalogRepository) Quarantine(ctx context.Context, cmd public.QuarantineCopy) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		c, err := r.loadCopyForUpdate(ctx, tx, cmd.CopyID)
		if err != nil {
			return err
		}
		events, err := domain.Quarantine(c, cmd.LoanID, cmd.Reason, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.CopyQuarantined)
		if err := r.updateCopyStatus(ctx, tx, c, domain.CopyQuarantined, ev.Reason, ev.QuarantinedAt); err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicCopyQuarantined, "catalog", "CopyQuarantined", uuid.NewString(), public.CopyStatusContract{
				CopyID:     ev.CopyID,
				Status:     string(domain.CopyQuarantined),
				OccurredAt: ev.QuarantinedAt,
			})
		}
		return nil
	})
}

func (r *CatalogRepository) ReleaseFromQuarantine(ctx context.Context, cmd public.ReleaseCopyFromQuarantine) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		c, err := r.loadCopyForUpdate(ctx, tx, cmd.CopyID)
		if err != nil {
			return err
		}
		events, err := domain.ReleaseFromQuarantine(c, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.CopyReleasedFromQuarantine)
		if err := r.updateCopyStatus(ctx, tx, c, domain.CopyAvailable, "", ev.ReleasedAt); err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicCopyRestocked, "catalog", "CopyReleasedFromQuarantine", uuid.NewString(), public.CopyStatusContract{
				CopyID:     ev.CopyID,
				Status:     string(domain.CopyAvailable),
				OccurredAt: ev.ReleasedAt,
			})
		}
		return nil
	})
}

func (r *CatalogRepository) Retire(ctx context.Context, cmd public.RetireCopy) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		c, err := r.loadCopyForUpdate(ctx, tx, cmd.CopyID)
		if err != nil {
			return err
		}
		events, err := domain.Retire(c, cmd.Reason, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.CopyRetired)
		if err := r.updateCopyStatus(ctx, tx, c, domain.CopyRetired, ev.Reason, ev.RetiredAt); err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicCopyRetired, "catalog", "CopyRetired", uuid.NewString(), public.CopyStatusContract{
				CopyID:     ev.CopyID,
				Status:     string(domain.CopyRetired),
				OccurredAt: ev.RetiredAt,
			})
		}
		return nil
	})
}

func (r *CatalogRepository) GetCopy(ctx context.Context, copyID string) (public.CopyView, error) {
	var v public.CopyView
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT copy_id, book_id, isbn, title, author, barcode, status, reason, added_at, updated_at
			FROM catalog.catalog_inventory
			WHERE copy_id = $1
		`, copyID).Scan(&v.CopyID, &v.BookID, &v.ISBN, &v.Title, &v.Author, &v.Barcode, &v.Status, &v.Reason, &v.AddedAt, &v.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrCopyNotFound
		}
		return err
	})
	return v, err
}

func (r *CatalogRepository) ListCatalog(ctx context.Context) ([]public.CopyView, error) {
	var out []public.CopyView
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT copy_id, book_id, isbn, title, author, barcode, status, reason, added_at, updated_at
			FROM catalog.catalog_inventory
			ORDER BY added_at DESC
		`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v public.CopyView
			if err := rows.Scan(&v.CopyID, &v.BookID, &v.ISBN, &v.Title, &v.Author, &v.Barcode, &v.Status, &v.Reason, &v.AddedAt, &v.UpdatedAt); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	if out == nil {
		out = []public.CopyView{}
	}
	return out, err
}
