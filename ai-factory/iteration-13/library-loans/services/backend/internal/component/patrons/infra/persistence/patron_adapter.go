package persistence

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/encryption"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// InlineProjector updates patron_summaries inside the write transaction.
type InlineProjector interface {
	Upsert(ctx context.Context, tx pgx.Tx, p domain.Patron, emailEnc, phoneEnc, addressEnc, emailBidx *string, version int64) error
}

// OutboxWriter writes integration contracts inside the write transaction.
type OutboxWriter interface {
	Write(ctx context.Context, tx pgx.Tx, patronID string, sourceVersion int64, emitted []any) error
}

// PostEraseHook runs strictly after an ErasePatron transaction commits.
type PostEraseHook interface {
	OnErased(ctx context.Context, patronID string) error
}

// PatronAdapterDeps groups explicit dependencies for the patrons persistence adapter.
type PatronAdapterDeps struct {
	DB       schemaiso.TxBeginner
	Crypto   CryptoDeps
	Inline   InlineProjector
	Outbox   OutboxWriter
	OnErased PostEraseHook
}

// NewPatronAdapter builds a transactional State-Based persistence.Adapter for Patron.
func NewPatronAdapter(deps PatronAdapterDeps) persistence.Adapter[domain.Patron, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Patron) ([]any, error)) error {
		var erased bool
		err := schemaiso.InTx(ctx, deps.DB, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, err := loadPatronTx(txCtx, tx, deps.Crypto, id)
			if errors.Is(err, persistence.ErrNotFound) {
				state, ver = domain.InitialPatron(id), 0
			} else if err != nil {
				return err
			}

			emitted, err := decide(state)
			if err != nil || len(emitted) == 0 {
				return err
			}

			next := state
			var registered bool
			var contactUpdated bool
			for _, ev := range emitted {
				switch ev.(type) {
				case events.PatronRegistered:
					registered = true
				case events.PatronContactUpdated:
					contactUpdated = true
				case events.PatronErased:
					erased = true
				}
				next = domain.EvolvePatron(next, ev)
			}

			var emailEnc, phoneEnc, addressEnc, emailBidx *string
			nextVer := ver + 1

			switch {
			case registered:
				if _, err := deps.Crypto.KeyStore.CreateKey(txCtx, tx, KeyScope, id); err != nil {
					if errors.Is(err, encryption.ErrKeyExists) || errors.Is(err, encryption.ErrKeyConflict) {
						return persistence.ErrConcurrencyConflict
					}
					if errors.Is(err, encryption.ErrKeyDestroyed) {
						return domain.ErrPatronErased
					}
					return fmt.Errorf("create patron key: %w", err)
				}
				ee, pe, ae, err := EncryptContact(txCtx, tx, deps.Crypto, id, next.Email, next.Phone, next.Address)
				if err != nil {
					return fmt.Errorf("encrypt patron contact: %w", err)
				}
				emailEnc, phoneEnc, addressEnc = &ee, &pe, &ae
				emailBidx = HashEmail(deps.Crypto.EmailHash, next.Email)
				if err := insertPatronTx(txCtx, tx, next, emailEnc, phoneEnc, addressEnc, emailBidx, nextVer); err != nil {
					return err
				}
			case erased:
				// Destroy subject DEK atomically with permanent tombstone and scrub all PII/blind index.
				if err := deps.Crypto.KeyStore.DestroyKeys(txCtx, tx, KeyScope, id); err != nil {
					return fmt.Errorf("destroy patron keys: %w", err)
				}
				if err := updatePatronErasedTx(txCtx, tx, next, ver, nextVer); err != nil {
					return err
				}
			case contactUpdated:
				ee, pe, ae, err := EncryptContact(txCtx, tx, deps.Crypto, id, next.Email, next.Phone, next.Address)
				if errors.Is(err, encryption.ErrKeyNotFound) {
					destroyed, checkErr := deps.Crypto.KeyStore.IsDestroyed(txCtx, tx, KeyScope, id)
					if checkErr != nil {
						return checkErr
					}
					if destroyed {
						return domain.ErrPatronErased
					}
					return fmt.Errorf("patron key missing: %w", err)
				}
				if err != nil {
					return fmt.Errorf("encrypt updated contact: %w", err)
				}
				emailEnc, phoneEnc, addressEnc = &ee, &pe, &ae
				emailBidx = HashEmail(deps.Crypto.EmailHash, next.Email)
				if err := updatePatronContactTx(txCtx, tx, next, emailEnc, phoneEnc, addressEnc, emailBidx, ver, nextVer); err != nil {
					return err
				}
			default:
				// Suspend or Reinstate preserves existing ciphertext columns untouched.
				emailEnc, phoneEnc, addressEnc, emailBidx, err = updatePatronStatusTx(txCtx, tx, next, ver, nextVer)
				if err != nil {
					return err
				}
			}

			if deps.Inline != nil {
				if err := deps.Inline.Upsert(txCtx, tx, next, emailEnc, phoneEnc, addressEnc, emailBidx, nextVer); err != nil {
					return err
				}
			}
			if deps.Outbox != nil {
				if err := deps.Outbox.Write(txCtx, tx, id, nextVer, emitted); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if erased {
			if deps.Crypto.Invalidate != nil {
				deps.Crypto.Invalidate()
			}
			if deps.OnErased != nil {
				// Scrub DLQ entries post-commit; never resurrect cleared payloads.
				if scrubErr := deps.OnErased.OnErased(ctx, id); scrubErr != nil {
					return fmt.Errorf("post-erase scrub: %w", scrubErr)
				}
			}
		}
		return nil
	})
}

func loadPatronTx(ctx context.Context, tx pgx.Tx, crypto CryptoDeps, id string) (domain.Patron, int64, error) {
	var p domain.Patron
	var emailEnc, phoneEnc, addressEnc *string
	var ver int64
	err := tx.QueryRow(ctx, `
		SELECT patron_id, membership_number, full_name, email_enc, phone_enc, address_enc,
		       status, suspension_reason, registered_at, updated_at, version
		FROM patrons.patrons
		WHERE patron_id = $1
		FOR UPDATE
	`, id).Scan(
		&p.PatronID,
		&p.MembershipNumber,
		&p.FullName,
		&emailEnc,
		&phoneEnc,
		&addressEnc,
		&p.Status,
		&p.SuspensionReason,
		&p.RegisteredAt,
		&p.UpdatedAt,
		&ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Patron{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Patron{}, 0, err
	}
	p.Exists = true
	if p.Status != domain.StatusErased {
		sessions := NewSessionCache(crypto.Envelope)
		defer sessions.Close()
		email, phone, addr, decErr := DecryptContact(ctx, tx, crypto, sessions, id, emailEnc, phoneEnc, addressEnc)
		if decErr != nil {
			return domain.Patron{}, 0, decErr
		}
		p.Email = email
		p.Phone = phone
		p.Address = addr
	}
	return p, ver, nil
}

func insertPatronTx(
	ctx context.Context,
	tx pgx.Tx,
	p domain.Patron,
	emailEnc, phoneEnc, addressEnc, emailBidx *string,
	ver int64,
) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO patrons.patrons (
			patron_id, membership_number, full_name, email_enc, phone_enc, address_enc,
			email_bidx, status, suspension_reason, registered_at, updated_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	`, p.PatronID, p.MembershipNumber, p.FullName, emailEnc, phoneEnc, addressEnc,
		emailBidx, p.Status, p.SuspensionReason, p.RegisteredAt, p.UpdatedAt, ver)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "idx_patrons_membership_active" || pgErr.ConstraintName == "idx_patrons_email_bidx_active" {
				return domain.ErrDuplicatePatron
			}
			return persistence.ErrConcurrencyConflict
		}
		return err
	}
	return nil
}

func updatePatronContactTx(
	ctx context.Context,
	tx pgx.Tx,
	p domain.Patron,
	emailEnc, phoneEnc, addressEnc, emailBidx *string,
	expectedVer, nextVer int64,
) error {
	tag, err := tx.Exec(ctx, `
		UPDATE patrons.patrons
		SET email_enc = $2, phone_enc = $3, address_enc = $4, email_bidx = $5,
		    updated_at = $6, version = $7
		WHERE patron_id = $1 AND version = $8 AND status <> 'erased'
	`, p.PatronID, emailEnc, phoneEnc, addressEnc, emailBidx, p.UpdatedAt, nextVer, expectedVer)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "idx_patrons_email_bidx_active" {
			return domain.ErrDuplicateEmail
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}

func updatePatronStatusTx(
	ctx context.Context,
	tx pgx.Tx,
	p domain.Patron,
	expectedVer, nextVer int64,
) (emailEnc, phoneEnc, addressEnc, emailBidx *string, err error) {
	err = tx.QueryRow(ctx, `
		UPDATE patrons.patrons
		SET status = $2, suspension_reason = $3, updated_at = $4, version = $5
		WHERE patron_id = $1 AND version = $6 AND status <> 'erased'
		RETURNING email_enc, phone_enc, address_enc, email_bidx
	`, p.PatronID, p.Status, p.SuspensionReason, p.UpdatedAt, nextVer, expectedVer).
		Scan(&emailEnc, &phoneEnc, &addressEnc, &emailBidx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, nil, persistence.ErrConcurrencyConflict
	}
	return emailEnc, phoneEnc, addressEnc, emailBidx, err
}

func updatePatronErasedTx(
	ctx context.Context,
	tx pgx.Tx,
	p domain.Patron,
	expectedVer, nextVer int64,
) error {
	tag, err := tx.Exec(ctx, `
		UPDATE patrons.patrons
		SET email_enc = NULL, phone_enc = NULL, address_enc = NULL, email_bidx = NULL,
		    status = $2, suspension_reason = '', updated_at = $3, version = $4
		WHERE patron_id = $1 AND version = $5
	`, p.PatronID, domain.StatusErased, p.UpdatedAt.UTC(), nextVer, expectedVer)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}
