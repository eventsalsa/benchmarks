package persistence

import (
	"context"
	"errors"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type CopyRepository struct {
	tx pgx.Tx
}

func NewCopyRepository(tx pgx.Tx) *CopyRepository {
	return &CopyRepository{tx: tx}
}

func (r *CopyRepository) Load(ctx context.Context, id string) (domain.CopyState, int64, error) {
	var state domain.CopyState
	var status string
	var isbn pgtype.Text
	var version int64
	err := r.tx.QueryRow(ctx, `
		SELECT title, isbn, status, added_at, COALESCE(active_loan_id::text, ''), version
		FROM copies WHERE copy_id = $1::uuid`, id,
	).Scan(&state.Title, &isbn, &status, &state.AddedAt, &state.ActiveLoanID, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.CopyState{}, 0, cqrspersistence.ErrNotFound
	}
	if err != nil {
		return domain.CopyState{}, 0, err
	}
	state.ID = id
	state.Exists = true
	state.Status = domain.CopyStatus(status)
	if isbn.Valid {
		v := isbn.String
		state.ISBN = &v
	}
	return state, version, nil
}

func (r *CopyRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.CopyState) error {
	if expectedVersion == 0 {
		_, err := r.tx.Exec(ctx, `
			INSERT INTO copies (copy_id, title, isbn, status, added_at, active_loan_id, version)
			VALUES ($1::uuid, $2, $3, $4, $5, NULLIF($6::text, '')::uuid, 1)`,
			id, state.Title, nullableStringValue(state.ISBN), string(state.Status), state.AddedAt, state.ActiveLoanID,
		)
		return mapDBError(err)
	}
	tag, err := r.tx.Exec(ctx, `
		UPDATE copies SET
			title = $2,
			isbn = $3,
			status = $4,
			added_at = $5,
			active_loan_id = NULLIF($6::text, '')::uuid,
			version = version + 1
		WHERE copy_id = $1::uuid AND version = $7`,
		id, state.Title, nullableStringValue(state.ISBN), string(state.Status), state.AddedAt, state.ActiveLoanID, expectedVersion,
	)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return nil
}

func nullableStringValue(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}
