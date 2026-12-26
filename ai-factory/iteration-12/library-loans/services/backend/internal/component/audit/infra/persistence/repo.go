package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/persistence"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/library-loans/services/backend/internal/component/audit/domain"
	events "github.com/example/library-loans/services/backend/internal/component/audit/domain/events/v1"
	auditqueriesv1 "github.com/example/library-loans/services/backend/internal/component/audit/public/queries/v1"
)

type Repo struct {
	pool *pgxpool.Pool
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) Adapter() persistence.Adapter[domain.AuditEntry, any] {
	return persistence.NewAdapter(
		func(ctx context.Context, id string, decide func(state domain.AuditEntry) ([]any, error)) error {
			return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
				var (
					e       domain.AuditEntry
					version int64
				)
				err := tx.QueryRow(ctx, `
					SELECT entry_id, loan_id, patron_id, copy_id, returned_at, damaged, overdue_days, recorded_at, version
					FROM audit.audit_entries WHERE entry_id = $1 FOR UPDATE
				`, id).Scan(&e.ID, &e.LoanID, &e.PatronID, &e.CopyID, &e.ReturnedAt, &e.Damaged, &e.OverdueDays, &e.RecordedAt, &version)
				if errors.Is(err, pgx.ErrNoRows) {
					e = domain.InitialAuditEntry(id)
					version = 0
				} else if err != nil {
					return err
				}
				e.Version = version

				emitted, err := decide(e)
				if err != nil {
					return err
				}
				if len(emitted) == 0 {
					return nil
				}
				next := e
				for _, ev := range emitted {
					next = domain.EvolveAuditEntry(next, ev)
				}
				for _, ev := range emitted {
					if rec, ok := ev.(events.ReturnAuditRecorded); ok {
						now := time.Now().UTC()
						tag, err := tx.Exec(ctx, `
							INSERT INTO audit.audit_entries (entry_id, loan_id, patron_id, copy_id, returned_at, damaged, overdue_days, recorded_at, version)
							VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
							ON CONFLICT (loan_id) DO NOTHING
						`, rec.EntryID, rec.LoanID, rec.PatronID, rec.CopyID, rec.ReturnedAt, rec.Damaged, rec.OverdueDays, now, next.Version)
						if err != nil {
							return fmt.Errorf("insert audit_entry: %w", err)
						}
						if tag.RowsAffected() == 0 {
							return nil
						}
						_, err = tx.Exec(ctx, `
							INSERT INTO audit.audit_records (entry_id, loan_id, patron_id, copy_id, returned_at, damaged, overdue_days, recorded_at)
							VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
							ON CONFLICT (loan_id) DO NOTHING
						`, rec.EntryID, rec.LoanID, rec.PatronID, rec.CopyID, rec.ReturnedAt, rec.Damaged, rec.OverdueDays, now)
						if err != nil {
							return fmt.Errorf("insert audit_records: %w", err)
						}
					}
				}
				return nil
			})
		},
	)
}

func (r *Repo) ListAuditRecords(ctx context.Context, loanID string) (*auditqueriesv1.AuditRecordList, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		rows pgx.Rows
	)
	if loanID != "" {
		rows, err = tx.Query(ctx, `
			SELECT entry_id, loan_id, patron_id, copy_id, returned_at, damaged, overdue_days, recorded_at
			FROM audit.audit_records WHERE loan_id = $1 ORDER BY recorded_at DESC
		`, loanID)
	} else {
		rows, err = tx.Query(ctx, `
			SELECT entry_id, loan_id, patron_id, copy_id, returned_at, damaged, overdue_days, recorded_at
			FROM audit.audit_records ORDER BY recorded_at DESC
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := &auditqueriesv1.AuditRecordList{}
	for rows.Next() {
		var (
			v          auditqueriesv1.AuditRecordView
			returnedAt time.Time
			recordedAt time.Time
		)
		if err := rows.Scan(&v.EntryId, &v.LoanId, &v.PatronId, &v.CopyId, &returnedAt, &v.Damaged, &v.OverdueDays, &recordedAt); err != nil {
			return nil, err
		}
		v.ReturnedAt = timestamppb.New(returnedAt)
		v.RecordedAt = timestamppb.New(recordedAt)
		list.Records = append(list.Records, &v)
	}
	return list, rows.Err()
}
