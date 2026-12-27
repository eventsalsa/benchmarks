// Package projections implements inline read-model updaters for catalog.
package projections

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
)

// CatalogProjector maintains catalog.book_catalog and catalog.copy_inventory inline.
type CatalogProjector struct{}

// UpsertBook updates catalog.book_catalog inside the write transaction.
func (CatalogProjector) UpsertBook(ctx context.Context, tx pgx.Tx, b domain.Book, version int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO catalog.book_catalog (book_id, isbn, title, author, published_year, added_at, updated_at, version)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (book_id) DO UPDATE SET
			title          = EXCLUDED.title,
			author         = EXCLUDED.author,
			published_year = EXCLUDED.published_year,
			updated_at     = EXCLUDED.updated_at,
			version        = EXCLUDED.version
	`, b.BookID, b.ISBN, b.Title, b.Author, b.PublishedYear, b.AddedAt, b.UpdatedAt, version)
	return err
}

// UpsertCopy updates catalog.copy_inventory inside the write transaction.
func (CatalogProjector) UpsertCopy(ctx context.Context, tx pgx.Tx, c domain.Copy, version int64) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO catalog.copy_inventory (
			copy_id, book_id, barcode, status, status_reason, active_loan_id, added_at, updated_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (copy_id) DO UPDATE SET
			status         = EXCLUDED.status,
			status_reason  = EXCLUDED.status_reason,
			active_loan_id = EXCLUDED.active_loan_id,
			updated_at     = EXCLUDED.updated_at,
			version        = EXCLUDED.version
	`, c.CopyID, c.BookID, c.Barcode, c.Status, c.StatusReason, c.ActiveLoanID, c.AddedAt, c.UpdatedAt, version)
	return err
}
