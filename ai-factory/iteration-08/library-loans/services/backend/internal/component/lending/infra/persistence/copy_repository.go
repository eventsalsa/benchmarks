package persistence

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
)

// CopyRepository persists the Copy aggregate row with optimistic concurrency control.
type CopyRepository struct {
	db DBTX
}

// NewCopyRepository creates a CopyRepository bound to db.
func NewCopyRepository(db DBTX) *CopyRepository {
	return &CopyRepository{db: db}
}

var _ cqrspersistence.StateRepository[domain.Copy] = (*CopyRepository)(nil)

// Load loads a copy row or returns persistence.ErrNotFound.
func (r *CopyRepository) Load(ctx context.Context, id string) (domain.Copy, int64, error) {
	var state domain.Copy
	var borrowerPatronID, checkoutRef, lastReturnRef string
	var reservationsJSON, cancelledJSON string
	var dueAt pgtype.Timestamptz
	var version int64
	err := r.db.QueryRow(ctx, `
		SELECT copy_id::text, isbn, title, daily_late_fee_cents, max_loan_days, status,
		       COALESCE(borrower_patron_id::text, ''), COALESCE(checkout_ref, ''),
		       due_at, COALESCE(last_return_ref, ''), ready_reservation_id, ready_patron_id,
		       reservations_json, cancelled_reservation_ids_json, version
		FROM lending_copies
		WHERE copy_id = $1::uuid`, id).Scan(
		&state.CopyID,
		&state.ISBN,
		&state.Title,
		&state.DailyLateFeeCents,
		&state.MaxLoanDays,
		&state.Status,
		&borrowerPatronID,
		&checkoutRef,
		&dueAt,
		&lastReturnRef,
		&state.ReadyReservationID,
		&state.ReadyPatronID,
		&reservationsJSON,
		&cancelledJSON,
		&version,
	)
	if err != nil {
		if isNoRows(err) {
			return domain.Copy{}, 0, cqrspersistence.ErrNotFound
		}
		return domain.Copy{}, 0, fmt.Errorf("load copy %s: %w", id, err)
	}
	state.BorrowerPatronID = borrowerPatronID
	state.CheckoutRef = checkoutRef
	state.LastReturnRef = lastReturnRef
	if dueAt.Valid {
		state.DueAt = dueAt.Time.UTC()
	}
	if err := unmarshalReservations([]byte(reservationsJSON), &state.Reservations); err != nil {
		return domain.Copy{}, 0, fmt.Errorf("decode reservations for copy %s: %w", id, err)
	}
	if err := unmarshalStrings([]byte(cancelledJSON), &state.CancelledReservationIDs); err != nil {
		return domain.Copy{}, 0, fmt.Errorf("decode cancelled reservations for copy %s: %w", id, err)
	}
	return state, version, nil
}

// Save inserts a new copy or updates it with a version-checked UPDATE.
func (r *CopyRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.Copy) error {
	var dueAt any
	if !state.DueAt.IsZero() {
		dueAt = state.DueAt.UTC()
	}
	reservationsJSON, err := marshalReservations(state.Reservations)
	if err != nil {
		return fmt.Errorf("encode reservations for copy %s: %w", id, err)
	}
	cancelledJSON, err := marshalStrings(state.CancelledReservationIDs)
	if err != nil {
		return fmt.Errorf("encode cancelled reservations for copy %s: %w", id, err)
	}
	if expectedVersion == 0 {
		_, err := r.db.Exec(ctx, `
			INSERT INTO lending_copies (
				copy_id, isbn, title, daily_late_fee_cents, max_loan_days, status,
				borrower_patron_id, checkout_ref, due_at, last_return_ref,
				ready_reservation_id, ready_patron_id, reservations_json, cancelled_reservation_ids_json, version
			) VALUES (
				$1::uuid, $2, $3, $4, $5, $6,
				NULLIF($7, '')::uuid, NULLIF($8, ''), $9::timestamptz, NULLIF($10, ''),
				$11, $12, $13::jsonb, $14::jsonb, 1
			)`,
			id, state.ISBN, state.Title, state.DailyLateFeeCents, state.MaxLoanDays, string(state.Status),
			state.BorrowerPatronID, state.CheckoutRef, dueAt, state.LastReturnRef,
			state.ReadyReservationID, state.ReadyPatronID, string(reservationsJSON), string(cancelledJSON),
		)
		if err != nil {
			if isUniqueViolation(err) {
				return cqrspersistence.ErrConcurrencyConflict
			}
			return fmt.Errorf("insert copy %s: %w", id, err)
		}
		return nil
	}

	tag, err := r.db.Exec(ctx, `
		UPDATE lending_copies SET
			isbn = $2,
			title = $3,
			daily_late_fee_cents = $4,
			max_loan_days = $5,
			status = $6,
			borrower_patron_id = NULLIF($7, '')::uuid,
			checkout_ref = NULLIF($8, ''),
			due_at = $9::timestamptz,
			last_return_ref = NULLIF($10, ''),
			ready_reservation_id = $11,
			ready_patron_id = $12,
			reservations_json = $13::jsonb,
			cancelled_reservation_ids_json = $14::jsonb,
			version = $15,
			updated_at = NOW()
		WHERE copy_id = $1::uuid AND version = $16`,
		id, state.ISBN, state.Title, state.DailyLateFeeCents, state.MaxLoanDays, string(state.Status),
		state.BorrowerPatronID, state.CheckoutRef, dueAt, state.LastReturnRef,
		state.ReadyReservationID, state.ReadyPatronID, string(reservationsJSON), string(cancelledJSON),
		expectedVersion+1, expectedVersion,
	)
	if err != nil {
		return fmt.Errorf("update copy %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return nil
}

func marshalReservations(reservations []domain.Reservation) ([]byte, error) {
	if reservations == nil {
		reservations = []domain.Reservation{}
	}
	return json.Marshal(reservations)
}

func unmarshalReservations(raw []byte, target *[]domain.Reservation) error {
	if len(raw) == 0 {
		*target = []domain.Reservation{}
		return nil
	}
	var decoded []domain.Reservation
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	if decoded == nil {
		decoded = []domain.Reservation{}
	}
	*target = decoded
	return nil
}

func marshalStrings(values []string) ([]byte, error) {
	if values == nil {
		values = []string{}
	}
	return json.Marshal(values)
}

func unmarshalStrings(raw []byte, target *[]string) error {
	if len(raw) == 0 {
		*target = []string{}
		return nil
	}
	var decoded []string
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	if decoded == nil {
		decoded = []string{}
	}
	*target = decoded
	return nil
}
