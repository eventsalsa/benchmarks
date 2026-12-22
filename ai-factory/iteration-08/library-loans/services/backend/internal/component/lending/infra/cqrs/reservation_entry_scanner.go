package cqrs

import (
	"github.com/jackc/pgx/v5"

	"example.com/library-loans/services/backend/internal/component/lending/public/queries"
)

const reservationEntryColumns = `reservation_id::text, copy_id::text, patron_id::text,
	status, queue_position, reserved_at, updated_at`

func scanReservationEntry(row pgx.Row) (queries.ReservationEntry, error) {
	var entry queries.ReservationEntry
	if err := row.Scan(
		&entry.ReservationID,
		&entry.CopyID,
		&entry.PatronID,
		&entry.Status,
		&entry.QueuePosition,
		&entry.ReservedAt,
		&entry.UpdatedAt,
	); err != nil {
		return queries.ReservationEntry{}, err
	}
	entry.ReservedAt = entry.ReservedAt.UTC()
	entry.UpdatedAt = entry.UpdatedAt.UTC()
	return entry, nil
}
