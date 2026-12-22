package persistence

import (
	"context"
	"fmt"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"

	"example.com/library-loans/services/backend/internal/component/lending/domain"
)

// LateFeeRepository persists the LateFee aggregate row with optimistic concurrency control.
type LateFeeRepository struct {
	db DBTX
}

// NewLateFeeRepository creates a LateFeeRepository bound to db.
func NewLateFeeRepository(db DBTX) *LateFeeRepository {
	return &LateFeeRepository{db: db}
}

var _ cqrspersistence.StateRepository[domain.LateFee] = (*LateFeeRepository)(nil)

// Load loads a late fee row or returns persistence.ErrNotFound.
func (r *LateFeeRepository) Load(ctx context.Context, id string) (domain.LateFee, int64, error) {
	var state domain.LateFee
	var version int64
	err := r.db.QueryRow(ctx, `
		SELECT fee_id::text, copy_id::text, patron_id::text, return_ref,
		       days_late, amount_cents, assessed_at, version
		FROM lending_late_fees
		WHERE fee_id = $1::uuid`, id).Scan(
		&state.FeeID,
		&state.CopyID,
		&state.PatronID,
		&state.ReturnRef,
		&state.DaysLate,
		&state.AmountCents,
		&state.AssessedAt,
		&version,
	)
	if err != nil {
		if isNoRows(err) {
			return domain.LateFee{}, 0, cqrspersistence.ErrNotFound
		}
		return domain.LateFee{}, 0, fmt.Errorf("load late fee %s: %w", id, err)
	}
	state.AssessedAt = state.AssessedAt.UTC()
	state.Registered = true
	return state, version, nil
}

// Save inserts a new late fee or updates it with a version-checked UPDATE.
func (r *LateFeeRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.LateFee) error {
	if expectedVersion == 0 {
		_, err := r.db.Exec(ctx, `
			INSERT INTO lending_late_fees (
				fee_id, copy_id, patron_id, return_ref, days_late, amount_cents, assessed_at, version
			) VALUES (
				$1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7::timestamptz, 1
			)`,
			id, state.CopyID, state.PatronID, state.ReturnRef, state.DaysLate, state.AmountCents, state.AssessedAt.UTC(),
		)
		if err != nil {
			if isUniqueViolation(err) {
				return cqrspersistence.ErrConcurrencyConflict
			}
			return fmt.Errorf("insert late fee %s: %w", id, err)
		}
		return nil
	}

	tag, err := r.db.Exec(ctx, `
		UPDATE lending_late_fees SET
			copy_id = $2::uuid,
			patron_id = $3::uuid,
			return_ref = $4,
			days_late = $5,
			amount_cents = $6,
			assessed_at = $7::timestamptz,
			version = $8
		WHERE fee_id = $1::uuid AND version = $9`,
		id, state.CopyID, state.PatronID, state.ReturnRef, state.DaysLate, state.AmountCents, state.AssessedAt.UTC(),
		expectedVersion+1, expectedVersion,
	)
	if err != nil {
		return fmt.Errorf("update late fee %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return nil
}
