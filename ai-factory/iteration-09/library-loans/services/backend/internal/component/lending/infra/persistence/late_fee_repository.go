package persistence

import (
	"context"
	"errors"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
)

type LateFeeRepository struct {
	tx pgx.Tx
}

func NewLateFeeRepository(tx pgx.Tx) *LateFeeRepository {
	return &LateFeeRepository{tx: tx}
}

func (r *LateFeeRepository) Load(ctx context.Context, id string) (domain.LateFeeState, int64, error) {
	var state domain.LateFeeState
	var version int64
	err := r.tx.QueryRow(ctx, `
		SELECT patron_id::text, amount_cents, overdue_days, assessed_at, version
		FROM late_fees WHERE loan_id = $1::uuid`, id,
	).Scan(&state.PatronID, &state.AmountCents, &state.OverdueDays, &state.AssessedAt, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.LateFeeState{}, 0, cqrspersistence.ErrNotFound
	}
	if err != nil {
		return domain.LateFeeState{}, 0, err
	}
	state.ID = id
	state.Exists = true
	return state, version, nil
}

func (r *LateFeeRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.LateFeeState) error {
	if expectedVersion == 0 {
		_, err := r.tx.Exec(ctx, `
			INSERT INTO late_fees (loan_id, patron_id, amount_cents, overdue_days, assessed_at, version)
			VALUES ($1::uuid, $2::uuid, $3, $4, $5, 1)`,
			id, state.PatronID, state.AmountCents, state.OverdueDays, state.AssessedAt,
		)
		return mapDBError(err)
	}
	tag, err := r.tx.Exec(ctx, `
		UPDATE late_fees SET
			patron_id = $2,
			amount_cents = $3,
			overdue_days = $4,
			assessed_at = $5,
			version = version + 1
		WHERE loan_id = $1::uuid AND version = $6`,
		id, state.PatronID, state.AmountCents, state.OverdueDays, state.AssessedAt, expectedVersion,
	)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return nil
}
