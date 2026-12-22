package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
	"example.com/library-loans/services/backend/internal/component/lending/domain/events/v1"
)

// ReservationProjection maintains the inline reservations read model.
type ReservationProjection struct{}

// NewReservationProjection creates the reservation projection effect.
func NewReservationProjection() *ReservationProjection {
	return &ReservationProjection{}
}

// ApplyCopyEvent updates the reservation row for a reservation lifecycle event.
func (p *ReservationProjection) ApplyCopyEvent(ctx context.Context, tx pgx.Tx, _ string, event domain.CopyEvent) error {
	switch ev := event.(type) {
	case v1.CopyReserved:
		_, err := tx.Exec(ctx, `
			INSERT INTO reservations (
				reservation_id, copy_id, patron_id, status, queue_position, reserved_at, updated_at
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, 'queued', $4, $5::timestamptz, NOW()
			)
			ON CONFLICT (reservation_id) DO UPDATE SET
				copy_id = EXCLUDED.copy_id,
				patron_id = EXCLUDED.patron_id,
				status = 'queued',
				queue_position = EXCLUDED.queue_position,
				reserved_at = EXCLUDED.reserved_at,
				updated_at = NOW()`,
			ev.ReservationID, ev.CopyID, ev.PatronID, ev.QueuePosition, ev.ReservedAt.UTC(),
		)
		if err != nil {
			return fmt.Errorf("upsert reservation %s: %w", ev.ReservationID, err)
		}
		return nil
	case v1.ReservationReady:
		return updateReservationStatus(ctx, tx, ev.ReservationID, ev.CopyID, "ready")
	case v1.ReservationClaimed:
		return updateReservationStatus(ctx, tx, ev.ReservationID, ev.CopyID, "claimed")
	case v1.ReservationCancelled:
		return updateReservationStatus(ctx, tx, ev.ReservationID, ev.CopyID, "cancelled")
	default:
		return nil
	}
}

func updateReservationStatus(ctx context.Context, tx pgx.Tx, reservationID, copyID, status string) error {
	tag, err := tx.Exec(ctx, `
		UPDATE reservations SET
			status = $3,
			updated_at = NOW()
		WHERE reservation_id = $1::uuid AND copy_id = $2::uuid`,
		reservationID, copyID, status,
	)
	if err != nil {
		return fmt.Errorf("mark reservation %s %s: %w", reservationID, status, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("reservation %s missing on %s", reservationID, status)
	}
	return nil
}
