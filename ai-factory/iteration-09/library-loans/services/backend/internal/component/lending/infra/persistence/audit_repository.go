package persistence

import (
	"context"
	"errors"

	cqrspersistence "eventsalsa.dev/cqrs/persistence"
	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
)

type ReturnAuditRepository struct {
	tx pgx.Tx
}

func NewReturnAuditRepository(tx pgx.Tx) *ReturnAuditRepository {
	return &ReturnAuditRepository{tx: tx}
}

func (r *ReturnAuditRepository) Load(ctx context.Context, id string) (domain.ReturnAuditState, int64, error) {
	var state domain.ReturnAuditState
	var version int64
	err := r.tx.QueryRow(ctx, `
		SELECT copy_id::text, patron_id::text, returned_at, condition, overdue_days, late_fee_cents, version
		FROM return_audit_entries WHERE loan_id = $1::uuid`, id,
	).Scan(&state.CopyID, &state.PatronID, &state.ReturnedAt, &state.Condition, &state.OverdueDays, &state.LateFeeCents, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ReturnAuditState{}, 0, cqrspersistence.ErrNotFound
	}
	if err != nil {
		return domain.ReturnAuditState{}, 0, err
	}
	state.ID = id
	state.Exists = true
	return state, version, nil
}

func (r *ReturnAuditRepository) Save(ctx context.Context, id string, expectedVersion int64, state domain.ReturnAuditState) error {
	if expectedVersion == 0 {
		_, err := r.tx.Exec(ctx, `
			INSERT INTO return_audit_entries (
				loan_id, copy_id, patron_id, returned_at, condition, overdue_days, late_fee_cents, recorded_at, version
			) VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $4, 1)`,
			id, state.CopyID, state.PatronID, state.ReturnedAt, state.Condition, state.OverdueDays, state.LateFeeCents,
		)
		return mapDBError(err)
	}
	tag, err := r.tx.Exec(ctx, `
		UPDATE return_audit_entries SET
			copy_id = $2::uuid,
			patron_id = $3::uuid,
			returned_at = $4,
			condition = $5,
			overdue_days = $6,
			late_fee_cents = $7,
			recorded_at = $4,
			version = version + 1
		WHERE loan_id = $1::uuid AND version = $8`,
		id, state.CopyID, state.PatronID, state.ReturnedAt, state.Condition, state.OverdueDays, state.LateFeeCents, expectedVersion,
	)
	if err != nil {
		return mapDBError(err)
	}
	if tag.RowsAffected() == 0 {
		return cqrspersistence.ErrConcurrencyConflict
	}
	return nil
}
