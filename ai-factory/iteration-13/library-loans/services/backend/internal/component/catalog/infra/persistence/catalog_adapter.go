// Package persistence implements state-based PostgreSQL storage for catalog.
package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/library-loans/services/backend/internal/component/catalog/domain"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// BookInlineProjector updates catalog.book_catalog inside the write transaction.
type BookInlineProjector interface {
	UpsertBook(ctx context.Context, tx pgx.Tx, b domain.Book, version int64) error
}

// CopyInlineProjector updates catalog.copy_inventory inside the write transaction.
type CopyInlineProjector interface {
	UpsertCopy(ctx context.Context, tx pgx.Tx, c domain.Copy, version int64) error
}

// OutboxWriter writes catalog integration contracts inside the write transaction.
type OutboxWriter interface {
	Write(ctx context.Context, tx pgx.Tx, copyID string, sourceVersion int64, emitted []any) error
}

// CopyStore coordinates atomic catalog.copies writes together with per-loan out-of-order fencing.
type CopyStore struct {
	db     schemaiso.TxBeginner
	inline CopyInlineProjector
	outbox OutboxWriter
}

// NewCopyStore builds a CopyStore.
func NewCopyStore(db schemaiso.TxBeginner, inline CopyInlineProjector, outbox OutboxWriter) *CopyStore {
	return &CopyStore{db: db, inline: inline, outbox: outbox}
}

// Adapter returns a standard persistence.Adapter[domain.Copy, any] for non-loan-fenced commands.
func (s *CopyStore) Adapter() persistence.Adapter[domain.Copy, any] {
	return NewCopyAdapter(s.db, s.inline, s.outbox)
}

// ApplyLoanTransition executes a loan-driven copy transition atomically under FOR UPDATE on catalog.copies,
// reading and recording catalog.processed_loans in the exact same transaction (even on idempotent no-ops)
// so out-of-order loan_checked_out / loan_returned deliveries never corrupt copy state.
func (s *CopyStore) ApplyLoanTransition(
	ctx context.Context,
	copyID, loanID, fenceState string,
	at time.Time,
	decide func(state domain.Copy, priorLoanState string) ([]any, error),
) ([]any, error) {
	var outEvents []any
	err := schemaiso.InTx(ctx, s.db, func(txCtx context.Context, tx pgx.Tx) error {
		state, ver, err := loadCopyTx(txCtx, tx, copyID)
		if errors.Is(err, persistence.ErrNotFound) {
			state, ver = domain.InitialCopy(copyID), 0
		} else if err != nil {
			return err
		}

		priorState, err := loadLoanFenceTx(txCtx, tx, loanID)
		if err != nil {
			return err
		}

		emitted, err := decide(state, priorState)
		if err != nil {
			return err
		}

		next := state
		for _, ev := range emitted {
			next = domain.EvolveCopy(next, ev)
		}

		if len(emitted) > 0 {
			nextVer := ver + 1
			if err := saveCopyTx(txCtx, tx, next, ver, nextVer); err != nil {
				return err
			}
			if s.inline != nil {
				if err := s.inline.UpsertCopy(txCtx, tx, next, nextVer); err != nil {
					return err
				}
			}
			if s.outbox != nil {
				if err := s.outbox.Write(txCtx, tx, copyID, nextVer, emitted); err != nil {
					return err
				}
			}
			// If a newer loan superseded a previous active loan, fence the old loan as returned
			// so a delayed checkout for the old loan can never overwrite the newer one.
			if fenceState == domain.LoanFenceCheckedOut &&
				state.Status == domain.CopyStatusCheckedOut &&
				state.ActiveLoanID != "" &&
				state.ActiveLoanID != loanID {
				if err := upsertLoanFenceTx(txCtx, tx, state.ActiveLoanID, copyID, domain.LoanFenceReturned, at.UTC()); err != nil {
					return err
				}
			}
		}

		// Record fence state unconditionally (including on idempotent no-ops) whenever loan_id is present,
		// never downgrading 'returned' back to 'checked_out'.
		if loanID != "" && fenceState != "" && state.Exists {
			if err := upsertLoanFenceTx(txCtx, tx, loanID, copyID, fenceState, at.UTC()); err != nil {
				return err
			}
		}
		outEvents = emitted
		return nil
	})
	return outEvents, err
}

func loadLoanFenceTx(ctx context.Context, tx pgx.Tx, loanID string) (string, error) {
	if loanID == "" {
		return "", nil
	}
	var state string
	err := tx.QueryRow(ctx, `
		SELECT state FROM catalog.processed_loans WHERE loan_id = $1
	`, loanID).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return state, err
}

func upsertLoanFenceTx(ctx context.Context, tx pgx.Tx, loanID, copyID, state string, at time.Time) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO catalog.processed_loans (loan_id, copy_id, state, updated_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (loan_id) DO UPDATE SET
			state = CASE
				WHEN catalog.processed_loans.state = 'returned' THEN 'returned'
				ELSE EXCLUDED.state
			END,
			updated_at = GREATEST(catalog.processed_loans.updated_at, EXCLUDED.updated_at)
	`, loanID, copyID, state, at)
	return err
}

// NewBookAdapter builds a transactional State-Based persistence.Adapter for Book.
func NewBookAdapter(db schemaiso.TxBeginner, inline BookInlineProjector) persistence.Adapter[domain.Book, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Book) ([]any, error)) error {
		return schemaiso.InTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, err := loadBookTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				state, ver = domain.InitialBook(id), 0
			} else if err != nil {
				return err
			}
			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := state
			for _, ev := range emitted {
				next = domain.EvolveBook(next, ev)
			}
			nextVer := ver + 1
			if err := saveBookTx(txCtx, tx, next, ver, nextVer); err != nil {
				return err
			}
			if inline != nil {
				return inline.UpsertBook(txCtx, tx, next, nextVer)
			}
			return nil
		})
	})
}

func loadBookTx(ctx context.Context, tx pgx.Tx, id string) (domain.Book, int64, error) {
	var b domain.Book
	var ver int64
	err := tx.QueryRow(ctx, `
		SELECT book_id, isbn, title, author, published_year, added_at, updated_at, version
		FROM catalog.books
		WHERE book_id = $1
		FOR UPDATE
	`, id).Scan(&b.BookID, &b.ISBN, &b.Title, &b.Author, &b.PublishedYear, &b.AddedAt, &b.UpdatedAt, &ver)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Book{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Book{}, 0, err
	}
	b.Exists = true
	return b, ver, nil
}

func saveBookTx(ctx context.Context, tx pgx.Tx, b domain.Book, expectedVer, nextVer int64) error {
	if expectedVer == 0 {
		_, err := tx.Exec(ctx, `
			INSERT INTO catalog.books (book_id, isbn, title, author, published_year, added_at, updated_at, version)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		`, b.BookID, b.ISBN, b.Title, b.Author, b.PublishedYear, b.AddedAt, b.UpdatedAt, nextVer)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				if pgErr.ConstraintName == "idx_catalog_books_isbn" {
					return domain.ErrISBNAlreadyExists
				}
				return persistence.ErrConcurrencyConflict
			}
			return err
		}
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE catalog.books
		SET title = $2, author = $3, published_year = $4, updated_at = $5, version = $6
		WHERE book_id = $1 AND version = $7
	`, b.BookID, b.Title, b.Author, b.PublishedYear, b.UpdatedAt, nextVer, expectedVer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}

// NewCopyAdapter builds a transactional State-Based persistence.Adapter for Copy.
func NewCopyAdapter(
	db schemaiso.TxBeginner,
	inline CopyInlineProjector,
	outbox OutboxWriter,
) persistence.Adapter[domain.Copy, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Copy) ([]any, error)) error {
		return schemaiso.InTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, err := loadCopyTx(txCtx, tx, id)
			if errors.Is(err, persistence.ErrNotFound) {
				state, ver = domain.InitialCopy(id), 0
			} else if err != nil {
				return err
			}
			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}
			next := state
			for _, ev := range emitted {
				next = domain.EvolveCopy(next, ev)
			}
			nextVer := ver + 1
			if err := saveCopyTx(txCtx, tx, next, ver, nextVer); err != nil {
				return err
			}
			if inline != nil {
				if err := inline.UpsertCopy(txCtx, tx, next, nextVer); err != nil {
					return err
				}
			}
			if outbox != nil {
				if err := outbox.Write(txCtx, tx, id, nextVer, emitted); err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func loadCopyTx(ctx context.Context, tx pgx.Tx, id string) (domain.Copy, int64, error) {
	var c domain.Copy
	var lastCheckedOutAt *time.Time
	var ver int64
	err := tx.QueryRow(ctx, `
		SELECT copy_id, book_id, barcode, status, status_reason, active_loan_id,
		       last_checked_out_at, last_loan_id, added_at, updated_at, version
		FROM catalog.copies
		WHERE copy_id = $1
		FOR UPDATE
	`, id).Scan(
		&c.CopyID, &c.BookID, &c.Barcode, &c.Status, &c.StatusReason, &c.ActiveLoanID,
		&lastCheckedOutAt, &c.LastLoanID, &c.AddedAt, &c.UpdatedAt, &ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Copy{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Copy{}, 0, err
	}
	if lastCheckedOutAt != nil {
		c.LastCheckedOutAt = lastCheckedOutAt.UTC()
	}
	c.Exists = true
	return c, ver, nil
}

func saveCopyTx(ctx context.Context, tx pgx.Tx, c domain.Copy, expectedVer, nextVer int64) error {
	var lastCheckedOutAt *time.Time
	if !c.LastCheckedOutAt.IsZero() {
		t := c.LastCheckedOutAt.UTC()
		lastCheckedOutAt = &t
	}
	if expectedVer == 0 {
		_, err := tx.Exec(ctx, `
			INSERT INTO catalog.copies (
				copy_id, book_id, barcode, status, status_reason, active_loan_id,
				last_checked_out_at, last_loan_id, added_at, updated_at, version
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		`, c.CopyID, c.BookID, c.Barcode, c.Status, c.StatusReason, c.ActiveLoanID,
			lastCheckedOutAt, c.LastLoanID, c.AddedAt, c.UpdatedAt, nextVer)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) {
				if pgErr.Code == "23503" {
					return domain.ErrBookNotFound
				}
				if pgErr.Code == "23505" {
					if pgErr.ConstraintName == "idx_catalog_copies_barcode" {
						return domain.ErrBarcodeExists
					}
					return persistence.ErrConcurrencyConflict
				}
			}
			return err
		}
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE catalog.copies
		SET status = $2, status_reason = $3, active_loan_id = $4,
		    last_checked_out_at = $5, last_loan_id = $6, updated_at = $7, version = $8
		WHERE copy_id = $1 AND version = $9
	`, c.CopyID, c.Status, c.StatusReason, c.ActiveLoanID,
		lastCheckedOutAt, c.LastLoanID, c.UpdatedAt, nextVer, expectedVer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}
