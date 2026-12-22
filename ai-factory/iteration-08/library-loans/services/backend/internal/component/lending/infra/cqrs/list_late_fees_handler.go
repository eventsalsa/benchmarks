package cqrs

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
)

// NewListLateFeesHandler lists late fees in a read-only transaction.
func NewListLateFeesHandler(pool *pgxpool.Pool) query.Handler[queries.ListLateFees, queries.ListLateFeesResult] {
	return query.Func[queries.ListLateFees, queries.ListLateFeesResult](
		func(ctx context.Context, _ queries.ListLateFees) (queries.ListLateFeesResult, error) {
			fees := make([]queries.LateFeeEntry, 0)
			err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
				rows, err := tx.Query(ctx, `SELECT `+lateFeeEntryColumns+` FROM late_fee_ledger ORDER BY assessed_at, fee_id`)
				if err != nil {
					return fmt.Errorf("list late fees: %w", err)
				}
				defer rows.Close()
				for rows.Next() {
					entry, scanErr := scanLateFeeEntry(rows)
					if scanErr != nil {
						return fmt.Errorf("scan late fee: %w", scanErr)
					}
					fees = append(fees, entry)
				}
				if err := rows.Err(); err != nil {
					return fmt.Errorf("iterate late fees: %w", err)
				}
				return nil
			})
			if err != nil {
				return queries.ListLateFeesResult{}, err
			}
			return queries.ListLateFeesResult{Fees: fees}, nil
		},
	)
}
