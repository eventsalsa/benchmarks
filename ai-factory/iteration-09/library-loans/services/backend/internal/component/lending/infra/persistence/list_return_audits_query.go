package persistence

import (
	"context"

	"example.com/library-lending/backend/internal/component/lending/domain"
	"github.com/jackc/pgx/v5"
)

func (s *QueryStore) ListReturnAudits(ctx context.Context, loanID string) ([]domain.ReturnAuditState, error) {
	var audits []domain.ReturnAuditState
	err := s.inReadTx(ctx, func(tx pgx.Tx) error {
		query := `
			SELECT loan_id::text, copy_id::text, patron_id::text, returned_at, condition, overdue_days, late_fee_cents
			FROM return_audit_entries
			ORDER BY returned_at DESC, loan_id ASC`
		var rows pgx.Rows
		var err error
		if loanID != "" {
			query = `
				SELECT loan_id::text, copy_id::text, patron_id::text, returned_at, condition, overdue_days, late_fee_cents
				FROM return_audit_entries
				WHERE loan_id = $1::uuid
				ORDER BY returned_at DESC, loan_id ASC`
			rows, err = tx.Query(ctx, query, loanID)
		} else {
			rows, err = tx.Query(ctx, query)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var state domain.ReturnAuditState
			if err := rows.Scan(&state.ID, &state.CopyID, &state.PatronID, &state.ReturnedAt, &state.Condition, &state.OverdueDays, &state.LateFeeCents); err != nil {
				return err
			}
			state.Exists = true
			audits = append(audits, state)
		}
		return rows.Err()
	})
	return audits, err
}
