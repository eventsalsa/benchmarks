package projections

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	eventsv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events/v1"
	queriesv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

// UpsertPatronLateFeeAssessment applies a LateFeeAssessed event to the
// patron_late_fees read model idempotently: redelivering the same loan_id
// never double-counts.
func UpsertPatronLateFeeAssessment(ctx context.Context, tx pgx.Tx, event *eventsv1.LateFeeAssessedEvent) error {
	updatedAt := time.Now().UTC()
	if parsed, err := time.Parse(time.RFC3339Nano, event.GetAssessedAt()); err == nil {
		updatedAt = parsed
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO patron_late_fees (patron_id, total_fee_cents, assessed_loans, updated_at)
		VALUES ($1::uuid, $2, jsonb_build_object($3::text, $2::bigint), $4)
		ON CONFLICT (patron_id) DO UPDATE SET
			total_fee_cents = patron_late_fees.total_fee_cents + EXCLUDED.total_fee_cents,
			assessed_loans = patron_late_fees.assessed_loans || EXCLUDED.assessed_loans,
			updated_at = EXCLUDED.updated_at
		WHERE NOT (patron_late_fees.assessed_loans ? $3::text)`,
		event.GetPatronId(), event.GetFeeCents(), event.GetLoanId(), updatedAt,
	)
	return err
}

// ReadPatronLateFeeSummary reads the async patron_late_fees summary inside
// the caller's read-only transaction. A patron without assessments yields an
// empty zero summary.
func ReadPatronLateFeeSummary(ctx context.Context, tx pgx.Tx, patronID string) (*queriesv1.PatronLateFeeSummary, error) {
	var (
		totalCents    int64
		assessedBytes []byte
		updatedAt     pgtype.Timestamptz
	)
	err := tx.QueryRow(ctx, `
		SELECT total_fee_cents, assessed_loans, updated_at
		FROM patron_late_fees
		WHERE patron_id = $1::uuid`,
		patronID,
	).Scan(&totalCents, &assessedBytes, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return &queriesv1.PatronLateFeeSummary{PatronId: patronID}, nil
	}
	if err != nil {
		return nil, err
	}
	assessed := map[string]int64{}
	if len(assessedBytes) > 0 {
		if unmarshalErr := json.Unmarshal(assessedBytes, &assessed); unmarshalErr != nil {
			return nil, unmarshalErr
		}
	}
	loanIDs := make([]string, 0, len(assessed))
	for loanID := range assessed {
		loanIDs = append(loanIDs, loanID)
	}
	sort.Strings(loanIDs)
	return &queriesv1.PatronLateFeeSummary{
		PatronId:      patronID,
		TotalFeeCents: totalCents,
		AssessedLoans: int64(len(loanIDs)),
		LoanIds:       loanIDs,
		UpdatedAt:     formatTimestamp(updatedAt),
	}, nil
}
