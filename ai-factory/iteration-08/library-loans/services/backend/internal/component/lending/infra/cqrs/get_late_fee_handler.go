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

// NewGetLateFeeHandler reads a single late fee in a read-only transaction.
func NewGetLateFeeHandler(pool *pgxpool.Pool) query.Handler[queries.GetLateFee, queries.LateFeeEntry] {
	return query.Func[queries.GetLateFee, queries.LateFeeEntry](
		func(ctx context.Context, q queries.GetLateFee) (queries.LateFeeEntry, error) {
			if _, err := uuid.Parse(q.FeeID); err != nil {
				return queries.LateFeeEntry{}, public.ErrLateFeeNotFound
			}
			var entry queries.LateFeeEntry
			err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
				row := tx.QueryRow(ctx, `SELECT `+lateFeeEntryColumns+` FROM late_fee_ledger WHERE fee_id = $1::uuid`, q.FeeID)
				loaded, scanErr := scanLateFeeEntry(row)
				if scanErr != nil {
					if isNoRows(scanErr) {
						return public.ErrLateFeeNotFound
					}
					return fmt.Errorf("query late fee %s: %w", q.FeeID, scanErr)
				}
				entry = loaded
				return nil
			})
			if err != nil {
				if errors.Is(err, public.ErrLateFeeNotFound) {
					return queries.LateFeeEntry{}, public.ErrLateFeeNotFound
				}
				return queries.LateFeeEntry{}, err
			}
			return entry, nil
		},
	)
}
