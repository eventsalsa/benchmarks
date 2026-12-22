package cqrs

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
)

// NewListCatalogHandler lists catalog entries in a read-only transaction.
func NewListCatalogHandler(pool *pgxpool.Pool) query.Handler[queries.ListCatalog, queries.ListCatalogResult] {
	return query.Func[queries.ListCatalog, queries.ListCatalogResult](
		func(ctx context.Context, _ queries.ListCatalog) (queries.ListCatalogResult, error) {
			entries := make([]queries.CatalogEntry, 0)
			err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
				rows, err := tx.Query(ctx, `SELECT `+catalogEntryColumns+` FROM catalog_entries ORDER BY copy_id`)
				if err != nil {
					return fmt.Errorf("list catalog entries: %w", err)
				}
				defer rows.Close()
				for rows.Next() {
					entry, scanErr := scanCatalogEntry(rows)
					if scanErr != nil {
						return fmt.Errorf("scan catalog entry: %w", scanErr)
					}
					entries = append(entries, entry)
				}
				if err := rows.Err(); err != nil {
					return fmt.Errorf("iterate catalog entries: %w", err)
				}
				return nil
			})
			if err != nil {
				return queries.ListCatalogResult{}, err
			}
			return queries.ListCatalogResult{Entries: entries}, nil
		},
	)
}
