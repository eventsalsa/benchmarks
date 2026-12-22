package cqrs

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/component/lending/public"
	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
)

// NewGetCatalogEntryHandler reads a single catalog entry in a read-only transaction.
func NewGetCatalogEntryHandler(pool *pgxpool.Pool) query.Handler[queries.GetCatalogEntry, queries.CatalogEntry] {
	return query.Func[queries.GetCatalogEntry, queries.CatalogEntry](
		func(ctx context.Context, q queries.GetCatalogEntry) (queries.CatalogEntry, error) {
			if _, err := uuid.Parse(q.CopyID); err != nil {
				return queries.CatalogEntry{}, public.ErrCopyNotFound
			}
			var entry queries.CatalogEntry
			err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
				row := tx.QueryRow(ctx, `SELECT `+catalogEntryColumns+` FROM catalog_entries WHERE copy_id = $1::uuid`, q.CopyID)
				loaded, scanErr := scanCatalogEntry(row)
				if scanErr != nil {
					if isNoRows(scanErr) {
						return public.ErrCopyNotFound
					}
					return fmt.Errorf("query catalog entry %s: %w", q.CopyID, scanErr)
				}
				entry = loaded
				return nil
			})
			if err != nil {
				if errors.Is(err, public.ErrCopyNotFound) {
					return queries.CatalogEntry{}, public.ErrCopyNotFound
				}
				return queries.CatalogEntry{}, err
			}
			return entry, nil
		},
	)
}

func isNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
