package projections

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/query"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpg "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"library-loans/internal/lending/domain"
	lendingpg "library-loans/internal/lending/infra/persistence"
	"library-loans/internal/lending/public"
	"library-loans/internal/lending/public/queries"
)

type Reader struct {
	pool     *pgxpool.Pool
	keyStore *encpg.Store
	env      *envelope.Envelope
	hasher   *hash.HMACHasher
}

func NewReader(pool *pgxpool.Pool, keyStore *encpg.Store, env *envelope.Envelope, hasher *hash.HMACHasher) *Reader {
	return &Reader{
		pool:     pool,
		keyStore: keyStore,
		env:      env,
		hasher:   hasher,
	}
}

func (r *Reader) Register(bus *query.Bus) error {
	if err := query.Register(bus, query.Func[queries.GetPatronV1, queries.PatronView](r.getPatron)); err != nil {
		return err
	}
	if err := query.Register(bus, query.Func[queries.GetPatronByEmailV1, queries.PatronView](r.getPatronByEmail)); err != nil {
		return err
	}
	if err := query.Register(bus, query.Func[queries.GetCopyV1, queries.CopyView](r.getCopy)); err != nil {
		return err
	}
	if err := query.Register(bus, query.Func[queries.GetLoanV1, queries.LoanView](r.getLoan)); err != nil {
		return err
	}
	if err := query.Register(bus, query.Func[queries.ListLoansByCopyV1, []queries.LoanView](r.listLoansByCopy)); err != nil {
		return err
	}
	if err := query.Register(bus, query.Func[queries.ListLateFeesByLoanV1, []queries.LateFeeView](r.listLateFeesByLoan)); err != nil {
		return err
	}
	if err := query.Register(bus, query.Func[queries.ListAuditEntriesByLoanV1, []queries.AuditEntryView](r.listAuditEntriesByLoan)); err != nil {
		return err
	}
	return nil
}

func (r *Reader) readTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Reader) getPatron(ctx context.Context, q queries.GetPatronV1) (queries.PatronView, error) {
	var out queries.PatronView
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		sessions := lendingpg.NewSessionCache(r.keyStore, r.env)
		defer sessions.Close()
		var err error
		out, err = r.scanPatron(ctx, tx, sessions, `
			SELECT patron_id, full_name, email_ciphertext, email_key_version,
			       phone_ciphertext, phone_key_version, status,
			       suspension_reason, suspended_at, suspension_lifted_at,
			       registered_at, updated_at, erased_at
			FROM patrons WHERE patron_id = $1`, q.PatronID)
		return err
	})
	return out, err
}

func (r *Reader) getPatronByEmail(ctx context.Context, q queries.GetPatronByEmailV1) (queries.PatronView, error) {
	var out queries.PatronView
	normalized := domain.NormalizeEmail(q.Email)
	if normalized == "" {
		return out, public.ErrPatronNotFound
	}
	bidx, err := hex.DecodeString(r.hasher.Hash(normalized))
	if err != nil {
		return out, fmt.Errorf("hash email: %w", err)
	}
	err = r.readTx(ctx, func(tx pgx.Tx) error {
		sessions := lendingpg.NewSessionCache(r.keyStore, r.env)
		defer sessions.Close()
		var err error
		out, err = r.scanPatron(ctx, tx, sessions, `
			SELECT patron_id, full_name, email_ciphertext, email_key_version,
			       phone_ciphertext, phone_key_version, status,
			       suspension_reason, suspended_at, suspension_lifted_at,
			       registered_at, updated_at, erased_at
			FROM patrons WHERE email_bidx = $1`, bidx)
		return err
	})
	return out, err
}

func (r *Reader) scanPatron(ctx context.Context, tx pgx.Tx, sessions *lendingpg.SessionCache, sql string, arg any) (queries.PatronView, error) {
	var (
		v                  queries.PatronView
		emailCiphertext    []byte
		emailKeyVersion    *int
		phoneCiphertext    []byte
		phoneKeyVersion    *int
		suspendedAt        *time.Time
		suspensionLiftedAt *time.Time
		erasedAt           *time.Time
	)
	err := tx.QueryRow(ctx, sql, arg).Scan(
		&v.PatronID, &v.FullName, &emailCiphertext, &emailKeyVersion,
		&phoneCiphertext, &phoneKeyVersion, &v.Status,
		&v.SuspensionReason, &suspendedAt, &suspensionLiftedAt,
		&v.RegisteredAt, &v.UpdatedAt, &erasedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return v, public.ErrPatronNotFound
		}
		return v, fmt.Errorf("query patron: %w", err)
	}
	v.SuspendedAt = suspendedAt
	v.SuspensionLiftedAt = suspensionLiftedAt
	v.ErasedAt = erasedAt
	if v.Status == "active" || v.Status == "suspended" {
		if len(emailCiphertext) > 0 && emailKeyVersion != nil {
			s, err := sessions.SessionByVersion(ctx, tx, lendingpg.PatronContactScope, v.PatronID, *emailKeyVersion)
			if err == nil {
				pt, err := s.Decrypt(emailCiphertext, []byte("lending:patron:"+v.PatronID+":email"))
				if err != nil {
					return v, fmt.Errorf("decrypt patron email: %w", err)
				}
				v.Email = string(pt)
			} else if !errors.Is(err, encryption.ErrKeyNotFound) {
				return v, fmt.Errorf("load email key: %w", err)
			}
		}
		if len(phoneCiphertext) > 0 && phoneKeyVersion != nil {
			s, err := sessions.SessionByVersion(ctx, tx, lendingpg.PatronContactScope, v.PatronID, *phoneKeyVersion)
			if err == nil {
				pt, err := s.Decrypt(phoneCiphertext, []byte("lending:patron:"+v.PatronID+":phone"))
				if err != nil {
					return v, fmt.Errorf("decrypt patron phone: %w", err)
				}
				v.Phone = string(pt)
			} else if !errors.Is(err, encryption.ErrKeyNotFound) {
				return v, fmt.Errorf("load phone key: %w", err)
			}
		}
	}
	return v, nil
}

func (r *Reader) getCopy(ctx context.Context, q queries.GetCopyV1) (queries.CopyView, error) {
	var v queries.CopyView
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT copy_id, isbn, title, author, status, active_loan_id,
			       quarantine_reason, registered_at, updated_at
			FROM copies WHERE copy_id = $1`, q.CopyID).Scan(
			&v.CopyID, &v.ISBN, &v.Title, &v.Author, &v.Status,
			&v.ActiveLoanID, &v.QuarantineReason, &v.RegisteredAt, &v.UpdatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrCopyNotFound
		}
		return err
	})
	return v, err
}

func (r *Reader) getLoan(ctx context.Context, q queries.GetLoanV1) (queries.LoanView, error) {
	var v queries.LoanView
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT loan_id, copy_id, patron_id, status, borrowed_at, due_at,
			       returned_at, condition, overdue_days
			FROM loans WHERE loan_id = $1`, q.LoanID).Scan(
			&v.LoanID, &v.CopyID, &v.PatronID, &v.Status, &v.BorrowedAt,
			&v.DueAt, &v.ReturnedAt, &v.Condition, &v.OverdueDays,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return public.ErrLoanNotFound
		}
		return err
	})
	return v, err
}

func (r *Reader) listLoansByCopy(ctx context.Context, q queries.ListLoansByCopyV1) ([]queries.LoanView, error) {
	out := []queries.LoanView{}
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT loan_id, copy_id, patron_id, status, borrowed_at, due_at,
			       returned_at, condition, overdue_days
			FROM loans WHERE copy_id = $1 ORDER BY borrowed_at DESC`, q.CopyID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v queries.LoanView
			if err := rows.Scan(&v.LoanID, &v.CopyID, &v.PatronID, &v.Status, &v.BorrowedAt,
				&v.DueAt, &v.ReturnedAt, &v.Condition, &v.OverdueDays); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

func (r *Reader) listLateFeesByLoan(ctx context.Context, q queries.ListLateFeesByLoanV1) ([]queries.LateFeeView, error) {
	out := []queries.LateFeeView{}
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT late_fee_id, loan_id, patron_id, overdue_days, amount_cents,
			       status, assessed_at, paid_at
			FROM late_fees WHERE loan_id = $1 ORDER BY assessed_at ASC`, q.LoanID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v queries.LateFeeView
			if err := rows.Scan(&v.LateFeeID, &v.LoanID, &v.PatronID, &v.OverdueDays,
				&v.AmountCents, &v.Status, &v.AssessedAt, &v.PaidAt); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}

func (r *Reader) listAuditEntriesByLoan(ctx context.Context, q queries.ListAuditEntriesByLoanV1) ([]queries.AuditEntryView, error) {
	out := []queries.AuditEntryView{}
	err := r.readTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT audit_id, loan_id, copy_id, patron_id, condition,
			       overdue_days, recorded_at
			FROM audit_entries WHERE loan_id = $1 ORDER BY recorded_at ASC`, q.LoanID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v queries.AuditEntryView
			if err := rows.Scan(&v.AuditID, &v.LoanID, &v.CopyID, &v.PatronID,
				&v.Condition, &v.OverdueDays, &v.RecordedAt); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}
