package projections

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
)

type LateFeesStore struct {
	pool *pgxpool.Pool
}

func NewLateFeesStore(pool *pgxpool.Pool) *LateFeesStore {
	return &LateFeesStore{pool: pool}
}

func (s *LateFeesStore) ApplyLateFeeAssessed(ctx context.Context, event *publicevents.LateFeeAssessed) error {
	assessedAt, err := parseEventTimestamp(event.GetAssessedAt())
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(
		ctx,
		`INSERT INTO lending.late_fees (loan_id, copy_id, patron_id, days_overdue, amount_cents, assessed_at)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 ON CONFLICT (loan_id) DO UPDATE SET
		   copy_id = EXCLUDED.copy_id,
		   patron_id = EXCLUDED.patron_id,
		   days_overdue = EXCLUDED.days_overdue,
		   amount_cents = EXCLUDED.amount_cents,
		   assessed_at = EXCLUDED.assessed_at`,
		event.GetLoanId(), event.GetCopyId(), event.GetPatronId(),
		event.GetDaysOverdue(), event.GetAmountCents(), assessedAt,
	)
	return err
}
