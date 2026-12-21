package projections

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
	queriesv1 "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/queries/v1"
)

// SyncReservationQueue upserts every reservation row for the copy inside the
// write transaction, keeping the inline reservation_queue read model consistent
// with ReservationQueue aggregate state.
func SyncReservationQueue(ctx context.Context, tx pgx.Tx, state domain.ReservationQueueState, updatedAt time.Time) error {
	for _, entry := range state.Entries {
		placedAt, err := requiredProjectionTimestamp(entry.PlacedAt)
		if err != nil {
			return err
		}
		readyAt, err := optionalProjectionTimestamp(entry.ReadyAt)
		if err != nil {
			return err
		}
		claimedAt, err := optionalProjectionTimestamp(entry.ClaimedAt)
		if err != nil {
			return err
		}
		cancelledAt, err := optionalProjectionTimestamp(entry.CancelledAt)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO reservation_queue (
				reservation_id, copy_id, patron_id, status, position, loan_id,
				placed_at, ready_at, claimed_at, cancelled_at, updated_at
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4, $5, $6::uuid,
				$7, $8, $9, $10, $11
			)
			ON CONFLICT (reservation_id) DO UPDATE SET
				copy_id = EXCLUDED.copy_id,
				patron_id = EXCLUDED.patron_id,
				status = EXCLUDED.status,
				position = EXCLUDED.position,
				loan_id = EXCLUDED.loan_id,
				placed_at = EXCLUDED.placed_at,
				ready_at = EXCLUDED.ready_at,
				claimed_at = EXCLUDED.claimed_at,
				cancelled_at = EXCLUDED.cancelled_at,
				updated_at = EXCLUDED.updated_at`,
			entry.ReservationID, state.ID, entry.PatronID, string(entry.Status), entry.Position,
			nullableUUID(entry.LoanID), placedAt, readyAt, claimedAt, cancelledAt, updatedAt.UTC(),
		)
		if err != nil {
			return err
		}
	}
	return nil
}

// GetReservationQueue reads a copy's reservation_queue rows ordered by queue
// position inside the caller's read-only transaction.
func GetReservationQueue(ctx context.Context, tx pgx.Tx, copyID string) (*queriesv1.ReservationQueueView, error) {
	rows, err := tx.Query(ctx, `
		SELECT reservation_id::text, copy_id::text, patron_id::text, status, position,
		       loan_id::text, placed_at, ready_at, claimed_at, cancelled_at
		FROM reservation_queue
		WHERE copy_id = $1::uuid
		ORDER BY position ASC, reservation_id ASC`,
		copyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := []*queriesv1.ReservationQueueEntry{}
	for rows.Next() {
		var (
			reservationID string
			rowCopyID     string
			patronID      string
			status        string
			position      int64
			loanID        pgtype.Text
			placedAt      pgtype.Timestamptz
			readyAt       pgtype.Timestamptz
			claimedAt     pgtype.Timestamptz
			cancelledAt   pgtype.Timestamptz
		)
		if err := rows.Scan(
			&reservationID, &rowCopyID, &patronID, &status, &position,
			&loanID, &placedAt, &readyAt, &claimedAt, &cancelledAt,
		); err != nil {
			return nil, err
		}
		entries = append(entries, &queriesv1.ReservationQueueEntry{
			ReservationId: reservationID,
			CopyId:        rowCopyID,
			PatronId:      patronID,
			Status:        status,
			Position:      position,
			LoanId:        loanID.String,
			PlacedAt:      formatTimestamp(placedAt),
			ReadyAt:       formatTimestamp(readyAt),
			ClaimedAt:     formatTimestamp(claimedAt),
			CancelledAt:   formatTimestamp(cancelledAt),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &queriesv1.ReservationQueueView{
		CopyId:  copyID,
		Entries: entries,
	}, nil
}

func requiredProjectionTimestamp(raw string) (time.Time, error) {
	return time.Parse(time.RFC3339Nano, raw)
}

func optionalProjectionTimestamp(raw string) (any, error) {
	if raw == "" {
		return nil, nil
	}
	parsed, err := requiredProjectionTimestamp(raw)
	if err != nil {
		return nil, err
	}
	return parsed, nil
}
