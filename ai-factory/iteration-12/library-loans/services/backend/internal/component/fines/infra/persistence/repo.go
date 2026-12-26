package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/persistence"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/library-loans/services/backend/internal/component/fines/domain"
	events "github.com/example/library-loans/services/backend/internal/component/fines/domain/events/v1"
	fineseventsv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/events/v1"
	finesqueriesv1 "github.com/example/library-loans/services/backend/internal/component/fines/public/queries/v1"
)

// OutboxWriter writes integration contract messages inside an active pgx.Tx.
type OutboxWriter interface {
	PublishTx(ctx context.Context, tx pgx.Tx, topic string, msgType string, bc string, eventID string, payload []byte) error
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

type Repo struct {
	pool   *pgxpool.Pool
	outbox OutboxWriter
}

func NewRepo(pool *pgxpool.Pool, outbox OutboxWriter) *Repo {
	return &Repo{pool: pool, outbox: outbox}
}

func (r *Repo) Adapter() persistence.Adapter[domain.Fine, any] {
	return persistence.NewAdapter(
		func(ctx context.Context, id string, decide func(state domain.Fine) ([]any, error)) error {
			return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
				state, expectedVersion, err := r.loadTx(ctx, tx, id)
				if errors.Is(err, persistence.ErrNotFound) {
					state = domain.InitialFine(id)
					expectedVersion = 0
				} else if err != nil {
					return err
				}

				emitted, err := decide(state)
				if err != nil {
					return err
				}
				if len(emitted) == 0 {
					return nil
				}

				next := state
				for _, ev := range emitted {
					next = domain.EvolveFine(next, ev)
				}
				for _, ev := range emitted {
					if err := r.applyEventTx(ctx, tx, expectedVersion, next, ev); err != nil {
						return err
					}
					expectedVersion++
				}
				return nil
			})
		},
	)
}

func (r *Repo) loadTx(ctx context.Context, tx pgx.Tx, id string) (domain.Fine, int64, error) {
	var (
		f      domain.Fine
		status string
		paidAt *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT fine_id, loan_id, patron_id, overdue_days, amount_cents, status, assessed_at, paid_at, version
		FROM fines.fines WHERE fine_id = $1 FOR UPDATE
	`, id).Scan(
		&f.ID, &f.LoanID, &f.PatronID, &f.OverdueDays, &f.AmountCents, &status, &f.AssessedAt, &paidAt, &f.Version,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Fine{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Fine{}, 0, err
	}
	f.Status = domain.FineStatus(status)
	if paidAt != nil {
		f.PaidAt = *paidAt
	}
	return f, f.Version, nil
}

func (r *Repo) applyEventTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, next domain.Fine, ev any) error {
	switch e := ev.(type) {
	case events.LateFeeAssessed:
		now := time.Now().UTC()
		tag, err := tx.Exec(ctx, `
			INSERT INTO fines.fines (fine_id, loan_id, patron_id, overdue_days, amount_cents, status, assessed_at, paid_at, version)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NULL, $8)
			ON CONFLICT (loan_id) DO NOTHING
		`, e.FineID, e.LoanID, e.PatronID, e.OverdueDays, e.AmountCents, string(domain.FineStatusOutstanding), now, next.Version)
		if err != nil {
			if isUniqueViolation(err) {
				return nil
			}
			return err
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO fines.patron_fines (fine_id, loan_id, patron_id, overdue_days, amount_cents, status, assessed_at, paid_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, NULL)
			ON CONFLICT (loan_id) DO NOTHING
		`, e.FineID, e.LoanID, e.PatronID, e.OverdueDays, e.AmountCents, string(domain.FineStatusOutstanding), now)
		if err != nil {
			return err
		}
		if r.outbox != nil {
			payload, err := proto.Marshal(&fineseventsv1.LateFeeAssessed{
				FineId:      e.FineID,
				LoanId:      e.LoanID,
				PatronId:    e.PatronID,
				OverdueDays: e.OverdueDays,
				AmountCents: e.AmountCents,
				OccurredAt:  timestamppb.New(now),
			})
			if err != nil {
				return fmt.Errorf("marshal LateFeeAssessed contract: %w", err)
			}
			if err := r.outbox.PublishTx(ctx, tx, fineseventsv1.TopicLateFeeAssessed, "LateFeeAssessed", "fines", e.FineID, payload); err != nil {
				return fmt.Errorf("publish LateFeeAssessed contract: %w", err)
			}
		}
		return nil

	case events.FinePaid:
		now := time.Now().UTC()
		tag, err := tx.Exec(ctx, `
			UPDATE fines.fines
			SET status = $2, paid_at = $3, version = $4
			WHERE fine_id = $1 AND version = $5
		`, e.FineID, string(domain.FineStatusPaid), now, next.Version, expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		_, err = tx.Exec(ctx, `
			UPDATE fines.patron_fines SET status = $2, paid_at = $3 WHERE fine_id = $1
		`, e.FineID, string(domain.FineStatusPaid), now)
		return err
	default:
		return fmt.Errorf("unsupported fine event %T", ev)
	}
}

func (r *Repo) GetFine(ctx context.Context, fineID string) (*finesqueriesv1.FineView, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		v          finesqueriesv1.FineView
		assessedAt time.Time
		paidAt     *time.Time
	)
	err = tx.QueryRow(ctx, `
		SELECT fine_id, loan_id, patron_id, overdue_days, amount_cents, status, assessed_at, paid_at
		FROM fines.patron_fines WHERE fine_id = $1
	`, fineID).Scan(
		&v.FineId, &v.LoanId, &v.PatronId, &v.OverdueDays, &v.AmountCents, &v.Status, &assessedAt, &paidAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrFineNotFound
	}
	if err != nil {
		return nil, err
	}
	v.AssessedAt = timestamppb.New(assessedAt)
	if paidAt != nil {
		v.PaidAt = timestamppb.New(*paidAt)
	}
	return &v, nil
}

func (r *Repo) ListPatronFines(ctx context.Context, patronID string) (*finesqueriesv1.FineList, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx, `
		SELECT fine_id, loan_id, patron_id, overdue_days, amount_cents, status, assessed_at, paid_at
		FROM fines.patron_fines WHERE patron_id = $1 ORDER BY assessed_at DESC
	`, patronID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := &finesqueriesv1.FineList{}
	for rows.Next() {
		var (
			v          finesqueriesv1.FineView
			assessedAt time.Time
			paidAt     *time.Time
		)
		if err := rows.Scan(&v.FineId, &v.LoanId, &v.PatronId, &v.OverdueDays, &v.AmountCents, &v.Status, &assessedAt, &paidAt); err != nil {
			return nil, err
		}
		v.AssessedAt = timestamppb.New(assessedAt)
		if paidAt != nil {
			v.PaidAt = timestamppb.New(*paidAt)
		}
		list.Fines = append(list.Fines, &v)
	}
	return list, rows.Err()
}
