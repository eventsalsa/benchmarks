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

// UpsertPatronLateFees applies a LateFeeAssessed event to the patron_late_fees
// read model idempotently inside one transaction: the detail entry and the
// aggregate totals/latest fields are updated once per (patron_id, loan_id).
func UpsertPatronLateFees(ctx context.Context, tx pgx.Tx, event *eventsv1.LateFeeAssessedEvent) error {
	assessedAt := time.Now().UTC()
	if parsed, err := time.Parse(time.RFC3339Nano, event.GetAssessedAt()); err == nil {
		assessedAt = parsed
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO patron_late_fee_entries (
			patron_id, loan_id, copy_id, late_days, fee_cents, assessed_at
		) VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6)
		ON CONFLICT (patron_id, loan_id) DO NOTHING`,
		event.GetPatronId(),
		event.GetLoanId(),
		event.GetCopyId(),
		event.GetLateDays(),
		event.GetFeeCents(),
		assessedAt,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO patron_late_fees (
			patron_id, total_fee_cents, assessed_loans, updated_at,
			last_fee_cents, last_loan_id, last_copy_id
		) VALUES (
			$1::uuid, $2, jsonb_build_object($3::text, $2::bigint), $4,
			$2, $3::uuid, $5::uuid
		)
		ON CONFLICT (patron_id) DO UPDATE SET
			total_fee_cents = patron_late_fees.total_fee_cents + EXCLUDED.total_fee_cents,
			assessed_loans = patron_late_fees.assessed_loans || EXCLUDED.assessed_loans,
			updated_at = EXCLUDED.updated_at,
			last_fee_cents = EXCLUDED.last_fee_cents,
			last_loan_id = EXCLUDED.last_loan_id,
			last_copy_id = EXCLUDED.last_copy_id`,
		event.GetPatronId(),
		event.GetFeeCents(),
		event.GetLoanId(),
		assessedAt,
		event.GetCopyId(),
	)
	return err
}

// GetPatronLateFees reads the async patron_late_fees summary including latest
// fields and ledger entries inside the caller's read-only transaction. A patron
// without assessments yields an empty zero summary.
func GetPatronLateFees(ctx context.Context, tx pgx.Tx, patronID string) (*queriesv1.PatronLateFeeSummary, error) {
	var (
		totalCents    int64
		assessedBytes []byte
		updatedAt     pgtype.Timestamptz
		lastFeeCents  int64
		lastLoanID    pgtype.Text
		lastCopyID    pgtype.Text
	)
	err := tx.QueryRow(ctx, `
		SELECT total_fee_cents, assessed_loans, updated_at,
		       last_fee_cents, last_loan_id::text, last_copy_id::text
		FROM patron_late_fees
		WHERE patron_id = $1::uuid`,
		patronID,
	).Scan(
		&totalCents, &assessedBytes, &updatedAt,
		&lastFeeCents, &lastLoanID, &lastCopyID,
	)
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

	entries, err := readPatronLateFeeEntries(ctx, tx, patronID)
	if err != nil {
		return nil, err
	}
	return &queriesv1.PatronLateFeeSummary{
		PatronId:      patronID,
		TotalFeeCents: totalCents,
		AssessedLoans: int64(len(loanIDs)),
		LoanIds:       loanIDs,
		UpdatedAt:     formatTimestamp(updatedAt),
		LastFeeCents:  lastFeeCents,
		LastLoanId:    lastLoanID.String,
		LastCopyId:    lastCopyID.String,
		Entries:       entries,
	}, nil
}

func readPatronLateFeeEntries(ctx context.Context, tx pgx.Tx, patronID string) ([]*queriesv1.PatronLateFeeEntry, error) {
	rows, err := tx.Query(ctx, `
		SELECT loan_id::text, copy_id::text, late_days, fee_cents, assessed_at
		FROM patron_late_fee_entries
		WHERE patron_id = $1::uuid
		ORDER BY assessed_at ASC, loan_id ASC`,
		patronID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []*queriesv1.PatronLateFeeEntry{}
	for rows.Next() {
		var (
			loanID     string
			copyID     string
			lateDays   int64
			feeCents   int64
			assessedAt pgtype.Timestamptz
		)
		if err := rows.Scan(&loanID, &copyID, &lateDays, &feeCents, &assessedAt); err != nil {
			return nil, err
		}
		entries = append(entries, &queriesv1.PatronLateFeeEntry{
			LoanId:     loanID,
			CopyId:     copyID,
			LateDays:   lateDays,
			FeeCents:   feeCents,
			AssessedAt: formatTimestamp(assessedAt),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}
