// Package persistence implements state-based PostgreSQL storage for lending.
package persistence

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/lending/domain"
	events "github.com/example/library-loans/services/backend/internal/component/lending/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// LoanInlineProjector updates lending.patron_loans inside the write transaction.
type LoanInlineProjector interface {
	UpsertLoan(ctx context.Context, tx pgx.Tx, l domain.Loan, version int64) error
}

// OutboxWriter writes lending integration contracts inside the write transaction.
type OutboxWriter interface {
	Write(ctx context.Context, tx pgx.Tx, loanID string, emitted []any) error
}

// NewLoanAdapter builds a transactional State-Based persistence.Adapter for Loan.
func NewLoanAdapter(
	db schemaiso.TxBeginner,
	inline LoanInlineProjector,
	outbox OutboxWriter,
) persistence.Adapter[domain.Loan, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Loan) ([]any, error)) error {
		return schemaiso.InTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, err := loadLoanTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				state, ver = domain.InitialLoan(id), 0
			} else if err != nil {
				return err
			}
			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := state
			var checkedOut bool
			for _, ev := range emitted {
				if _, ok := ev.(events.LoanCheckedOut); ok {
					checkedOut = true
				}
				next = domain.EvolveLoan(next, ev)
			}
			if checkedOut {
				if err := checkEligibilityTx(txCtx, tx, next.PatronID, next.CopyID); err != nil {
					return err
				}
			}
			nextVer := ver + 1
			if err := saveLoanTx(txCtx, tx, next, ver, nextVer); err != nil {
				return err
			}
			if inline != nil {
				if err := inline.UpsertLoan(txCtx, tx, next, nextVer); err != nil {
					return err
				}
			}
			if outbox != nil {
				if err := outbox.Write(txCtx, tx, id, emitted); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func checkEligibilityTx(ctx context.Context, tx pgx.Tx, patronID, copyID string) error {
	var pStatus string
	err := tx.QueryRow(ctx, `SELECT status FROM lending.patron_standings WHERE patron_id = $1 FOR SHARE`, patronID).Scan(&pStatus)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && pStatus != domain.StandingActive) {
		return domain.ErrPatronNotEligible
	}
	if err != nil {
		return err
	}

	var cStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM lending.copy_availability WHERE copy_id = $1 FOR SHARE`, copyID).Scan(&cStatus)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && cStatus != domain.AvailabilityAvailable) {
		return domain.ErrCopyNotAvailable
	}
	return err
}

func loadLoanTx(ctx context.Context, tx pgx.Tx, id string) (domain.Loan, int64, error) {
	var l domain.Loan
	var ver int64
	err := tx.QueryRow(ctx, `
		SELECT loan_id, patron_id, copy_id, status, checked_out_at, due_at,
		       returned_at, return_condition, overdue_days, notes, version
		FROM lending.loans
		WHERE loan_id = $1
		FOR UPDATE
	`, id).Scan(
		&l.LoanID, &l.PatronID, &l.CopyID, &l.Status, &l.CheckedOutAt, &l.DueAt,
		&l.ReturnedAt, &l.ReturnCondition, &l.OverdueDays, &l.Notes, &ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Loan{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Loan{}, 0, err
	}
	l.Exists = true
	return l, ver, nil
}

func saveLoanTx(ctx context.Context, tx pgx.Tx, l domain.Loan, expectedVer, nextVer int64) error {
	if expectedVer == 0 {
		_, err := tx.Exec(ctx, `
			INSERT INTO lending.loans (
				loan_id, patron_id, copy_id, status, checked_out_at, due_at,
				returned_at, return_condition, overdue_days, notes, version
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		`, l.LoanID, l.PatronID, l.CopyID, l.Status, l.CheckedOutAt, l.DueAt,
			l.ReturnedAt, l.ReturnCondition, l.OverdueDays, l.Notes, nextVer)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				if pgErr.ConstraintName == "idx_lending_loans_active_copy" {
					return domain.ErrCopyAlreadyCheckedOut
				}
				return persistence.ErrConcurrencyConflict
			}
			return err
		}
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE lending.loans
		SET status = $2, returned_at = $3, return_condition = $4, overdue_days = $5,
		    notes = $6, version = $7
		WHERE loan_id = $1 AND version = $8
	`, l.LoanID, l.Status, l.ReturnedAt, l.ReturnCondition, l.OverdueDays, l.Notes, nextVer, expectedVer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}

// StandingStore persists lending.patron_standings with producer source_version ordering.
type StandingStore struct{ db schemaiso.TxBeginner }

// NewStandingStore constructs a StandingStore.
func NewStandingStore(db schemaiso.TxBeginner) *StandingStore { return &StandingStore{db: db} }

// Adapter returns a persistence.Adapter[domain.PatronStanding, any] for compatibility.
func (st *StandingStore) Adapter() persistence.Adapter[domain.PatronStanding, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.PatronStanding) ([]any, error)) error {
		_, err := st.ApplySync(ctx, id, 0, decide)
		return err
	})
}

// ApplySync executes a PatronStanding update atomically, storing the highest producer source_version.
func (st *StandingStore) ApplySync(
	ctx context.Context,
	id string,
	incomingVersion int64,
	decide func(domain.PatronStanding) ([]any, error),
) ([]any, error) {
	var out []any
	err := schemaiso.InTx(ctx, st.db, func(txCtx context.Context, tx pgx.Tx) error {
		var s domain.PatronStanding
		var ver int64
		err := tx.QueryRow(txCtx, `
			SELECT patron_id, status, updated_at, source_version, version
			FROM lending.patron_standings
			WHERE patron_id = $1
			FOR UPDATE
		`, id).Scan(&s.PatronID, &s.Status, &s.UpdatedAt, &s.SourceVersion, &ver)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			s, ver = domain.InitialPatronStanding(id), 0
		case err != nil:
			return err
		default:
			s.Exists = true
		}
		emitted, err := decide(s)
		if err != nil || len(emitted) == 0 {
			return err
		}
		next := s
		for _, ev := range emitted {
			next = domain.EvolvePatronStanding(next, ev)
		}
		nextSourceVer := s.SourceVersion
		if incomingVersion > nextSourceVer {
			nextSourceVer = incomingVersion
		}
		if ver == 0 {
			_, err = tx.Exec(txCtx, `
				INSERT INTO lending.patron_standings (patron_id, status, updated_at, source_version, version)
				VALUES ($1,$2,$3,$4,1)
			`, next.PatronID, next.Status, next.UpdatedAt, nextSourceVer)
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return persistence.ErrConcurrencyConflict
				}
				return err
			}
			out = emitted
			return nil
		}
		tag, err := tx.Exec(txCtx, `
			UPDATE lending.patron_standings
			SET status = $2, updated_at = $3, source_version = $4, version = version + 1
			WHERE patron_id = $1 AND version = $5
		`, next.PatronID, next.Status, next.UpdatedAt, nextSourceVer, ver)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		out = emitted
		return nil
	})
	return out, err
}

// NewStandingAdapter builds a State-Based persistence.Adapter for PatronStanding.
func NewStandingAdapter(db schemaiso.TxBeginner) persistence.Adapter[domain.PatronStanding, any] {
	return NewStandingStore(db).Adapter()
}

// AvailabilityStore persists lending.copy_availability with producer source_version ordering.
type AvailabilityStore struct{ db schemaiso.TxBeginner }

// NewAvailabilityStore constructs an AvailabilityStore.
func NewAvailabilityStore(db schemaiso.TxBeginner) *AvailabilityStore {
	return &AvailabilityStore{db: db}
}

// Adapter returns a persistence.Adapter[domain.CopyAvailability, any] for compatibility.
func (st *AvailabilityStore) Adapter() persistence.Adapter[domain.CopyAvailability, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.CopyAvailability) ([]any, error)) error {
		_, err := st.ApplySync(ctx, id, 0, decide)
		return err
	})
}

// ApplySync executes a CopyAvailability update atomically, storing the highest producer source_version.
func (st *AvailabilityStore) ApplySync(
	ctx context.Context,
	id string,
	incomingVersion int64,
	decide func(domain.CopyAvailability) ([]any, error),
) ([]any, error) {
	var out []any
	err := schemaiso.InTx(ctx, st.db, func(txCtx context.Context, tx pgx.Tx) error {
		var s domain.CopyAvailability
		var ver int64
		err := tx.QueryRow(txCtx, `
			SELECT copy_id, status, reason, updated_at, source_version, version
			FROM lending.copy_availability
			WHERE copy_id = $1
			FOR UPDATE
		`, id).Scan(&s.CopyID, &s.Status, &s.Reason, &s.UpdatedAt, &s.SourceVersion, &ver)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			s, ver = domain.InitialCopyAvailability(id), 0
		case err != nil:
			return err
		default:
			s.Exists = true
		}
		emitted, err := decide(s)
		if err != nil || len(emitted) == 0 {
			return err
		}
		next := s
		for _, ev := range emitted {
			next = domain.EvolveCopyAvailability(next, ev)
		}
		nextSourceVer := s.SourceVersion
		if incomingVersion > nextSourceVer {
			nextSourceVer = incomingVersion
		}
		if ver == 0 {
			_, err = tx.Exec(txCtx, `
				INSERT INTO lending.copy_availability (copy_id, status, reason, updated_at, source_version, version)
				VALUES ($1,$2,$3,$4,$5,1)
			`, next.CopyID, next.Status, next.Reason, next.UpdatedAt, nextSourceVer)
			if err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return persistence.ErrConcurrencyConflict
				}
				return err
			}
			out = emitted
			return nil
		}
		tag, err := tx.Exec(txCtx, `
			UPDATE lending.copy_availability
			SET status = $2, reason = $3, updated_at = $4, source_version = $5, version = version + 1
			WHERE copy_id = $1 AND version = $6
		`, next.CopyID, next.Status, next.Reason, next.UpdatedAt, nextSourceVer, ver)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		out = emitted
		return nil
	})
	return out, err
}

// NewAvailabilityAdapter builds a State-Based persistence.Adapter for CopyAvailability.
func NewAvailabilityAdapter(db schemaiso.TxBeginner) persistence.Adapter[domain.CopyAvailability, any] {
	return NewAvailabilityStore(db).Adapter()
}
