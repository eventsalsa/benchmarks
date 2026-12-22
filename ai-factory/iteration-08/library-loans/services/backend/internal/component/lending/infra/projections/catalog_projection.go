package projections

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// CatalogProjection maintains the inline catalog_entries read model.
type CatalogProjection struct{}

// NewCatalogProjection creates the catalog projection effect.
func NewCatalogProjection() *CatalogProjection {
	return &CatalogProjection{}
}

// ApplyCopyEvent upserts or updates the catalog row for a copy event.
func (p *CatalogProjection) ApplyCopyEvent(ctx context.Context, tx pgx.Tx, _ string, event domain.CopyEvent) error {
	switch ev := event.(type) {
	case v1.CopyRegistered:
		_, err := tx.Exec(ctx, `
			INSERT INTO catalog_entries (
				copy_id, isbn, title, daily_late_fee_cents, max_loan_days,
				status, borrower_patron_id, due_at, updated_at
			) VALUES (
				$1::uuid, $2, $3, $4, $5, 'available', NULL, NULL, NOW()
			)
			ON CONFLICT (copy_id) DO UPDATE SET
				isbn = EXCLUDED.isbn,
				title = EXCLUDED.title,
				daily_late_fee_cents = EXCLUDED.daily_late_fee_cents,
				max_loan_days = EXCLUDED.max_loan_days,
				status = 'available',
				borrower_patron_id = NULL,
				due_at = NULL,
				updated_at = NOW()`,
			ev.CopyID, ev.ISBN, ev.Title, ev.DailyLateFeeCents, ev.MaxLoanDays,
		)
		if err != nil {
			return fmt.Errorf("upsert catalog entry %s: %w", ev.CopyID, err)
		}
		return nil
	case v1.CopyCheckedOut:
		tag, err := tx.Exec(ctx, `
			UPDATE catalog_entries SET
				status = 'checked_out',
				borrower_patron_id = $2::uuid,
				due_at = $3::timestamptz,
				updated_at = NOW()
			WHERE copy_id = $1::uuid`,
			ev.CopyID, ev.PatronID, ev.DueAt.UTC(),
		)
		if err != nil {
			return fmt.Errorf("mark catalog entry %s checked out: %w", ev.CopyID, err)
		}
		if tag.RowsAffected() == 0 {
			return fmt.Errorf("catalog entry %s missing on checkout", ev.CopyID)
		}
		return nil
	case v1.LoanReturnedOnTime:
		return markCatalogAvailable(ctx, tx, ev.CopyID)
	case v1.LoanReturnedLate:
		return markCatalogAvailable(ctx, tx, ev.CopyID)
	case v1.ReservationReady:
		return markCatalogReserved(ctx, tx, ev.CopyID)
	case v1.ReservationCancelled:
		wasReady, err := reservationWasReady(ctx, tx, ev.CopyID, ev.ReservationID)
		if err != nil {
			return err
		}
		if !wasReady {
			return nil
		}
		return markCatalogAvailable(ctx, tx, ev.CopyID)
	default:
		return nil
	}
}

func reservationWasReady(ctx context.Context, tx pgx.Tx, copyID, reservationID string) (bool, error) {
	var status string
	err := tx.QueryRow(ctx, `
		SELECT status FROM reservations
		WHERE reservation_id = $1::uuid AND copy_id = $2::uuid`,
		reservationID, copyID,
	).Scan(&status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("check reservation %s status: %w", reservationID, err)
	}
	return status == "ready", nil
}

func markCatalogReserved(ctx context.Context, tx pgx.Tx, copyID string) error {
	tag, err := tx.Exec(ctx, `
		UPDATE catalog_entries SET
			status = 'reserved',
			borrower_patron_id = NULL,
			due_at = NULL,
			updated_at = NOW()
		WHERE copy_id = $1::uuid`, copyID)
	if err != nil {
		return fmt.Errorf("mark catalog entry %s reserved: %w", copyID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("catalog entry %s missing on reservation ready", copyID)
	}
	return nil
}

func markCatalogAvailable(ctx context.Context, tx pgx.Tx, copyID string) error {
	tag, err := tx.Exec(ctx, `
		UPDATE catalog_entries SET
			status = 'available',
			borrower_patron_id = NULL,
			due_at = NULL,
			updated_at = NOW()
		WHERE copy_id = $1::uuid`, copyID)
	if err != nil {
		return fmt.Errorf("mark catalog entry %s available: %w", copyID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("catalog entry %s missing on return", copyID)
	}
	return nil
}
