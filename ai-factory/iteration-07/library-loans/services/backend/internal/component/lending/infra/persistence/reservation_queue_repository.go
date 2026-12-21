package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"

	persist "eventsalsa.dev/cqrs/persistence"

	domain "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/domain"
)

// ReservationQueueRepository implements
// persistence.StateRepository[domain.ReservationQueueState] over an explicit
// pgx.Tx with optimistic concurrency control.
type ReservationQueueRepository struct {
	tx pgx.Tx
}

var _ persist.StateRepository[domain.ReservationQueueState] = (*ReservationQueueRepository)(nil)

// NewReservationQueueRepository binds the ReservationQueue repository to an explicit transaction.
func NewReservationQueueRepository(tx pgx.Tx) *ReservationQueueRepository {
	return &ReservationQueueRepository{tx: tx}
}

// Load reads the current ReservationQueue aggregate state and its version.
func (r *ReservationQueueRepository) Load(ctx context.Context, id string) (domain.ReservationQueueState, int64, error) {
	if !validUUID(id) {
		return domain.ReservationQueueState{}, 0, persist.ErrNotFound
	}
	var (
		version      int64
		entriesBytes []byte
	)
	err := r.tx.QueryRow(ctx, `
		SELECT version, entries
		FROM reservation_queues
		WHERE id = $1::uuid`,
		id,
	).Scan(&version, &entriesBytes)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ReservationQueueState{}, 0, persist.ErrNotFound
	}
	if err != nil {
		return domain.ReservationQueueState{}, 0, err
	}
	entries := []domain.ReservationQueueEntry{}
	if len(entriesBytes) > 0 {
		if unmarshalErr := json.Unmarshal(entriesBytes, &entries); unmarshalErr != nil {
			return domain.ReservationQueueState{}, 0, unmarshalErr
		}
	}
	return domain.ReservationQueueState{ID: id, Entries: entries}, version, nil
}

// Save inserts (expectedVersion == 0) or updates guarded by WHERE id = $1 AND version = $2.
func (r *ReservationQueueRepository) Save(
	ctx context.Context,
	id string,
	expectedVersion int64,
	state domain.ReservationQueueState,
) error {
	entries := state.Entries
	if entries == nil {
		entries = []domain.ReservationQueueEntry{}
	}
	entriesJSON, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	nextVersion := expectedVersion + 1
	if expectedVersion == 0 {
		_, err = r.tx.Exec(ctx, `
			INSERT INTO reservation_queues (id, version, entries)
			VALUES ($1::uuid, $2, $3::jsonb)`,
			id, nextVersion, string(entriesJSON),
		)
		if err != nil {
			if isUniqueViolation(err) {
				return persist.ErrConcurrencyConflict
			}
			return err
		}
		return nil
	}
	tag, err := r.tx.Exec(ctx, `
		UPDATE reservation_queues
		SET version = $2, entries = $3::jsonb
		WHERE id = $1::uuid AND version = $4`,
		id, nextVersion, string(entriesJSON), expectedVersion,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return persist.ErrConcurrencyConflict
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return persist.ErrConcurrencyConflict
	}
	return nil
}

// LookupReadyReservation reads the active ready reservation for copyID from
// the inline reservation_queue lookup table inside the caller's explicit tx.
func LookupReadyReservation(ctx context.Context, tx pgx.Tx, copyID string) (*domain.ReadyReservation, error) {
	if !validUUID(copyID) {
		return nil, nil
	}
	var reservationID, patronID string
	err := tx.QueryRow(ctx, `
		SELECT reservation_id::text, patron_id::text
		FROM reservation_queue
		WHERE copy_id = $1::uuid AND status = 'ready'
		ORDER BY position ASC
		LIMIT 1`,
		copyID,
	).Scan(&reservationID, &patronID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &domain.ReadyReservation{
		ReservationID: reservationID,
		PatronID:      patronID,
	}, nil
}

func validUUID(raw string) bool {
	if raw == "" {
		return false
	}
	parsed, err := uuid.Parse(raw)
	return err == nil && parsed != uuid.Nil()
}
