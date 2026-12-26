package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/fines/public"
)

type OutboxPublishFunc func(ctx context.Context, tx pgx.Tx, topic, bc, msgType, eventID string, payload any) error

type FineRepository struct {
	pool   *pgxpool.Pool
	outbox OutboxPublishFunc
}

func NewFineRepository(pool *pgxpool.Pool, outbox OutboxPublishFunc) *FineRepository {
	return &FineRepository{pool: pool, outbox: outbox}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *FineRepository) AssessLateFee(ctx context.Context, cmd public.AssessLateFee) error {
	now := cmd.AssessedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	fineID := cmd.FineID
	if fineID == "" {
		fineID = uuid.NewString()
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		events, err := domain.AssessLateFee(domain.InitialFine(fineID), cmd.LoanID, cmd.PatronID, cmd.DaysOverdue, cmd.AmountCents, cmd.Currency, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.LateFeeAssessed)

		_, err = tx.Exec(ctx, `
			INSERT INTO fines.fines
				(fine_id, loan_id, patron_id, days_overdue, amount_cents, currency, status, waive_reason, version, assessed_at)
			VALUES ($1, $2, $3, $4, $5, $6, 'unpaid', '', 1, $7)
		`, ev.FineID, ev.LoanID, ev.PatronID, ev.DaysOverdue, ev.AmountCents, ev.Currency, ev.AssessedAt)
		if err != nil {
			if isUniqueViolation(err) {
				// Idempotent duplicate delivery for the same loan_id.
				return nil
			}
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO fines.patron_fines
				(fine_id, loan_id, patron_id, days_overdue, amount_cents, currency, status, waive_reason, assessed_at)
			VALUES ($1, $2, $3, $4, $5, $6, 'unpaid', '', $7)
		`, ev.FineID, ev.LoanID, ev.PatronID, ev.DaysOverdue, ev.AmountCents, ev.Currency, ev.AssessedAt)
		if err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicLateFeeAssessed, "fines", "LateFeeAssessed", uuid.NewString(), public.FineContract{
				FineID:      ev.FineID,
				LoanID:      ev.LoanID,
				PatronID:    ev.PatronID,
				AmountCents: ev.AmountCents,
				Status:      domain.StatusUnpaid,
				OccurredAt:  ev.AssessedAt,
			})
		}
		return nil
	})
}

func (r *FineRepository) loadForUpdate(ctx context.Context, tx pgx.Tx, fineID string) (domain.Fine, error) {
	var f domain.Fine
	err := tx.QueryRow(ctx, `
		SELECT fine_id, loan_id, patron_id, days_overdue, amount_cents, currency, status, waive_reason, version, assessed_at, settled_at
		FROM fines.fines
		WHERE fine_id = $1
		FOR UPDATE
	`, fineID).Scan(&f.ID, &f.LoanID, &f.PatronID, &f.DaysOverdue, &f.AmountCents, &f.Currency, &f.Status, &f.WaiveReason, &f.Version, &f.AssessedAt, &f.SettledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.InitialFine(fineID), nil
	}
	return f, err
}

func (r *FineRepository) Pay(ctx context.Context, cmd public.PayFine) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		f, err := r.loadForUpdate(ctx, tx, cmd.FineID)
		if err != nil {
			return err
		}
		events, err := domain.Pay(f, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.FinePaid)
		tag, err := tx.Exec(ctx, `
			UPDATE fines.fines
			SET status = 'paid', settled_at = $2, version = version + 1
			WHERE fine_id = $1 AND version = $3
		`, f.ID, ev.PaidAt, f.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrFineNotFound
		}
		if _, err := tx.Exec(ctx, `
			UPDATE fines.patron_fines SET status = 'paid', settled_at = $2 WHERE fine_id = $1
		`, f.ID, ev.PaidAt); err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicFinePaid, "fines", "FinePaid", uuid.NewString(), public.FineContract{
				FineID:      f.ID,
				LoanID:      f.LoanID,
				PatronID:    f.PatronID,
				AmountCents: f.AmountCents,
				Status:      domain.StatusPaid,
				OccurredAt:  ev.PaidAt,
			})
		}
		return nil
	})
}

func (r *FineRepository) Waive(ctx context.Context, cmd public.WaiveFine) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		f, err := r.loadForUpdate(ctx, tx, cmd.FineID)
		if err != nil {
			return err
		}
		events, err := domain.Waive(f, cmd.Reason, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.FineWaived)
		tag, err := tx.Exec(ctx, `
			UPDATE fines.fines
			SET status = 'waived', waive_reason = $2, settled_at = $3, version = version + 1
			WHERE fine_id = $1 AND version = $4
		`, f.ID, ev.Reason, ev.WaivedAt, f.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrFineNotFound
		}
		if _, err := tx.Exec(ctx, `
			UPDATE fines.patron_fines SET status = 'waived', waive_reason = $2, settled_at = $3 WHERE fine_id = $1
		`, f.ID, ev.Reason, ev.WaivedAt); err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicFineWaived, "fines", "FineWaived", uuid.NewString(), public.FineContract{
				FineID:      f.ID,
				LoanID:      f.LoanID,
				PatronID:    f.PatronID,
				AmountCents: f.AmountCents,
				Status:      domain.StatusWaived,
				OccurredAt:  ev.WaivedAt,
			})
		}
		return nil
	})
}

func (r *FineRepository) ListPatronFines(ctx context.Context, patronID, status string) ([]public.FineView, error) {
	var out []public.FineView
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var rows pgx.Rows
		var err error
		if status != "" {
			rows, err = tx.Query(ctx, `
				SELECT fine_id, loan_id, patron_id, days_overdue, amount_cents, currency, status, waive_reason, assessed_at, settled_at
				FROM fines.patron_fines
				WHERE patron_id = $1 AND status = $2
				ORDER BY assessed_at DESC
			`, patronID, status)
		} else {
			rows, err = tx.Query(ctx, `
				SELECT fine_id, loan_id, patron_id, days_overdue, amount_cents, currency, status, waive_reason, assessed_at, settled_at
				FROM fines.patron_fines
				WHERE patron_id = $1
				ORDER BY assessed_at DESC
			`, patronID)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v public.FineView
			if err := rows.Scan(&v.FineID, &v.LoanID, &v.PatronID, &v.DaysOverdue, &v.AmountCents, &v.Currency, &v.Status, &v.WaiveReason, &v.AssessedAt, &v.SettledAt); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	if out == nil {
		out = []public.FineView{}
	}
	return out, err
}
