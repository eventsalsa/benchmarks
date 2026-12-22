package cqrs

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/cqrs/query"

	"example.com/library-loans/services/backend/internal/component/lending/public"
	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
)

// NewGetPatronLateFeeSummaryHandler reads a patron summary in a read-only transaction.
func NewGetPatronLateFeeSummaryHandler(pool *pgxpool.Pool) query.Handler[queries.GetPatronLateFeeSummary, queries.PatronLateFeeSummary] {
	return query.Func[queries.GetPatronLateFeeSummary, queries.PatronLateFeeSummary](
		func(ctx context.Context, q queries.GetPatronLateFeeSummary) (queries.PatronLateFeeSummary, error) {
			if _, err := uuid.Parse(q.PatronID); err != nil {
				return queries.PatronLateFeeSummary{}, public.ErrInvalidArgument
			}
			summary := queries.PatronLateFeeSummary{PatronID: q.PatronID}
			err := pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
				var lastAssessedAt pgtype.Timestamptz
				scanErr := tx.QueryRow(ctx, `
					SELECT fee_count, total_amount_cents, last_assessed_at
					FROM patron_late_fee_summaries
					WHERE patron_id = $1::uuid`, q.PatronID,
				).Scan(&summary.FeeCount, &summary.TotalAmountCents, &lastAssessedAt)
				if scanErr != nil {
					if errors.Is(scanErr, pgx.ErrNoRows) {
						return nil
					}
					return fmt.Errorf("query patron late fee summary %s: %w", q.PatronID, scanErr)
				}
				if lastAssessedAt.Valid {
					last := lastAssessedAt.Time.UTC()
					summary.LastAssessedAt = &last
				}
				return nil
			})
			if err != nil {
				return queries.PatronLateFeeSummary{}, err
			}
			return summary, nil
		},
	)
}
