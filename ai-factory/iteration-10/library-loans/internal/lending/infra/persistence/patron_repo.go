package persistence

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpg "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"library-loans/internal/lending/domain"
	eventsv1 "library-loans/internal/lending/domain/events/v1"
)

type PatronRepository struct {
	pool       *pgxpool.Pool
	keyStore   *encpg.Store
	env        *envelope.Envelope
	hasher     *hash.HMACHasher
	invalidate func()
}

func NewPatronRepository(pool *pgxpool.Pool, keyStore *encpg.Store, env *envelope.Envelope, hasher *hash.HMACHasher, invalidate func()) *PatronRepository {
	if invalidate == nil {
		invalidate = func() {}
	}
	return &PatronRepository{
		pool:       pool,
		keyStore:   keyStore,
		env:        env,
		hasher:     hasher,
		invalidate: invalidate,
	}
}

func (r *PatronRepository) EmailBlindIndex(email string) ([]byte, error) {
	normalized := domain.NormalizeEmail(email)
	if normalized == "" {
		return nil, nil
	}
	return hex.DecodeString(r.hasher.Hash(normalized))
}

func (r *PatronRepository) Adapter() persistence.Adapter[domain.PatronState, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(state domain.PatronState) ([]any, error)) error {
		erased := false
		err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
			// Serialize concurrent lifecycle writes for the same patron_id so
			// parallel RegisterPatron calls never race on CreateKey or email_bidx.
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('patron:' || $1))`, id); err != nil {
				return fmt.Errorf("lock patron %s: %w", id, err)
			}

			sessions := NewSessionCache(r.keyStore, r.env)
			defer sessions.Close()

			destroyed, err := r.keyStore.IsDestroyed(ctx, tx, PatronContactScope, id)
			if err != nil {
				return fmt.Errorf("check patron key tombstone: %w", err)
			}

			state, err := r.loadTx(ctx, tx, sessions, id)
			if err != nil && !errors.Is(err, persistence.ErrNotFound) {
				return err
			}
			if errors.Is(err, persistence.ErrNotFound) {
				state = domain.InitialPatron(id)
				if destroyed {
					state.Status = domain.PatronStatusErased
				}
			}

			events, err := decide(state)
			if err != nil {
				return err
			}
			if len(events) == 0 {
				return nil
			}

			expectedVersion := state.Version
			next := state
			for _, ev := range events {
				next = domain.EvolvePatron(next, ev)
			}

			for _, ev := range events {
				switch e := ev.(type) {
				case eventsv1.PatronRegistered:
					if destroyed {
						return domain.ErrPatronKeyDestroyed
					}
					if err := r.insertRegisteredTx(ctx, tx, next, e); err != nil {
						return err
					}
				case eventsv1.PatronContactUpdated:
					if err := r.updateContactTx(ctx, tx, sessions, expectedVersion, next, e); err != nil {
						return err
					}
				case eventsv1.PatronErased:
					if err := r.eraseTx(ctx, tx, expectedVersion, next, e); err != nil {
						return err
					}
					erased = true
				case eventsv1.PatronSuspended:
					if err := r.updateSuspensionTx(ctx, tx, expectedVersion, next); err != nil {
						return err
					}
				case eventsv1.PatronSuspensionLifted:
					if err := r.updateSuspensionTx(ctx, tx, expectedVersion, next); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if erased {
			// Invalidate caching keyring strictly post-commit.
			r.invalidate()
		}
		return nil
	})
}

func (r *PatronRepository) loadTx(ctx context.Context, tx pgx.Tx, sessions *SessionCache, id string) (domain.PatronState, error) {
	var (
		state              domain.PatronState
		status             string
		emailCiphertext    []byte
		emailKeyVersion    *int
		phoneCiphertext    []byte
		phoneKeyVersion    *int
		suspendedAt        *time.Time
		suspensionLiftedAt *time.Time
		erasedAt           *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT patron_id, full_name, email_ciphertext, email_key_version,
		       phone_ciphertext, phone_key_version, status,
		       suspension_reason, suspended_at, suspension_lifted_at,
		       registered_at, updated_at, erased_at, version
		FROM patrons
		WHERE patron_id = $1
		FOR UPDATE`, id).Scan(
		&state.ID, &state.FullName, &emailCiphertext, &emailKeyVersion,
		&phoneCiphertext, &phoneKeyVersion, &status,
		&state.SuspensionReason, &suspendedAt, &suspensionLiftedAt,
		&state.RegisteredAt, &state.UpdatedAt, &erasedAt, &state.Version,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.PatronState{}, persistence.ErrNotFound
		}
		return domain.PatronState{}, fmt.Errorf("load patron %s: %w", id, err)
	}
	state.Status = domain.PatronStatus(status)
	state.SuspendedAt = suspendedAt
	state.SuspensionLiftedAt = suspensionLiftedAt
	state.ErasedAt = erasedAt

	if state.Status == domain.PatronStatusActive || state.Status == domain.PatronStatusSuspended {
		if len(emailCiphertext) > 0 && emailKeyVersion != nil {
			s, err := sessions.SessionByVersion(ctx, tx, PatronContactScope, state.ID, *emailKeyVersion)
			if err == nil {
				pt, err := s.Decrypt(emailCiphertext, patronFieldAAD(state.ID, "email"))
				if err != nil {
					return domain.PatronState{}, fmt.Errorf("decrypt patron email: %w", err)
				}
				state.Email = string(pt)
			} else if !isKeyNotFound(err) {
				return domain.PatronState{}, fmt.Errorf("load patron email key: %w", err)
			}
		}
		if len(phoneCiphertext) > 0 && phoneKeyVersion != nil {
			s, err := sessions.SessionByVersion(ctx, tx, PatronContactScope, state.ID, *phoneKeyVersion)
			if err == nil {
				pt, err := s.Decrypt(phoneCiphertext, patronFieldAAD(state.ID, "phone"))
				if err != nil {
					return domain.PatronState{}, fmt.Errorf("decrypt patron phone: %w", err)
				}
				state.Phone = string(pt)
			} else if !isKeyNotFound(err) {
				return domain.PatronState{}, fmt.Errorf("load patron phone key: %w", err)
			}
		}
	}
	return state, nil
}

func (r *PatronRepository) insertRegisteredTx(ctx context.Context, tx pgx.Tx, state domain.PatronState, ev eventsv1.PatronRegistered) error {
	key, err := r.keyStore.CreateKey(ctx, tx, PatronContactScope, ev.PatronID)
	if err != nil {
		if isKeyDestroyed(err) {
			return domain.ErrPatronKeyDestroyed
		}
		return fmt.Errorf("create patron key: %w", err)
	}
	session, err := r.env.OpenSession(ctx, key)
	if err != nil {
		return fmt.Errorf("open patron session: %w", err)
	}
	defer session.Close()

	emailCT, err := session.Encrypt([]byte(ev.Email), patronFieldAAD(ev.PatronID, "email"))
	if err != nil {
		return fmt.Errorf("encrypt patron email: %w", err)
	}
	phoneCT, err := session.Encrypt([]byte(ev.Phone), patronFieldAAD(ev.PatronID, "phone"))
	if err != nil {
		return fmt.Errorf("encrypt patron phone: %w", err)
	}
	bidx, err := r.EmailBlindIndex(ev.Email)
	if err != nil {
		return fmt.Errorf("hash patron email: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO patrons (
			patron_id, full_name, email_ciphertext, email_key_version,
			phone_ciphertext, phone_key_version, email_bidx, status,
			registered_at, updated_at, erased_at, version
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,NULL,$11)`,
		ev.PatronID, ev.FullName, emailCT, key.KeyVersion,
		phoneCT, key.KeyVersion, bidx, string(state.Status),
		ev.RegisteredAt, ev.RegisteredAt, state.Version,
	)
	if err != nil {
		if pgErrorCode(err) == pgUniqueViolation {
			if pgConstraintName(err) == "idx_patrons_email_bidx" {
				return domain.ErrEmailAlreadyRegistered
			}
			return persistence.ErrConcurrencyConflict
		}
		return fmt.Errorf("insert patron: %w", err)
	}
	return nil
}

func (r *PatronRepository) updateContactTx(ctx context.Context, tx pgx.Tx, sessions *SessionCache, expectedVersion int64, state domain.PatronState, ev eventsv1.PatronContactUpdated) error {
	session, keyVersion, err := sessions.ActiveSession(ctx, tx, PatronContactScope, ev.PatronID)
	if err != nil {
		if isKeyNotFound(err) {
			return domain.ErrPatronErased
		}
		return fmt.Errorf("get active patron key: %w", err)
	}
	emailCT, err := session.Encrypt([]byte(ev.Email), patronFieldAAD(ev.PatronID, "email"))
	if err != nil {
		return fmt.Errorf("encrypt patron email: %w", err)
	}
	phoneCT, err := session.Encrypt([]byte(ev.Phone), patronFieldAAD(ev.PatronID, "phone"))
	if err != nil {
		return fmt.Errorf("encrypt patron phone: %w", err)
	}
	bidx, err := r.EmailBlindIndex(ev.Email)
	if err != nil {
		return fmt.Errorf("hash patron email: %w", err)
	}

	tag, err := tx.Exec(ctx, `
		UPDATE patrons
		SET email_ciphertext = $2,
		    email_key_version = $3,
		    phone_ciphertext = $4,
		    phone_key_version = $5,
		    email_bidx = $6,
		    updated_at = $7,
		    version = $8
		WHERE patron_id = $1 AND version = $9 AND status IN ('active', 'suspended')`,
		ev.PatronID, emailCT, keyVersion, phoneCT, keyVersion, bidx, ev.UpdatedAt, state.Version, expectedVersion,
	)
	if err != nil {
		if pgErrorCode(err) == pgUniqueViolation && pgConstraintName(err) == "idx_patrons_email_bidx" {
			return domain.ErrEmailAlreadyRegistered
		}
		return fmt.Errorf("update patron contact: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}

func (r *PatronRepository) eraseTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, state domain.PatronState, ev eventsv1.PatronErased) error {
	if err := r.keyStore.DestroyKeys(ctx, tx, PatronContactScope, ev.PatronID); err != nil {
		return fmt.Errorf("destroy patron keys: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE patrons
		SET email_ciphertext = NULL,
		    email_key_version = NULL,
		    phone_ciphertext = NULL,
		    phone_key_version = NULL,
		    email_bidx = NULL,
		    status = 'erased',
		    suspension_reason = '',
		    suspended_at = NULL,
		    updated_at = $2,
		    erased_at = $3,
		    version = $4
		WHERE patron_id = $1 AND version = $5`,
		ev.PatronID, ev.ErasedAt, ev.ErasedAt, state.Version, expectedVersion,
	)
	if err != nil {
		return fmt.Errorf("erase patron row: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}

func (r *PatronRepository) updateSuspensionTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, state domain.PatronState) error {
	var liftSeq int64
	if state.Status == domain.PatronStatusActive {
		if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(assessed_seq), 0) FROM late_fees WHERE patron_id = $1`, state.ID).Scan(&liftSeq); err != nil {
			return fmt.Errorf("snapshot late fee seq for patron %s: %w", state.ID, err)
		}
		tag, err := tx.Exec(ctx, `
			UPDATE patrons
			SET status = $2,
			    suspension_reason = $3,
			    suspended_at = $4,
			    suspension_lifted_at = $5,
			    suspension_lifted_after_seq = $6,
			    updated_at = $7,
			    version = $8
			WHERE patron_id = $1 AND version = $9 AND status IN ('active', 'suspended')`,
			state.ID, string(state.Status), state.SuspensionReason, state.SuspendedAt,
			state.SuspensionLiftedAt, liftSeq, state.UpdatedAt, state.Version, expectedVersion,
		)
		if err != nil {
			return fmt.Errorf("lift patron suspension: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	}
	tag, err := tx.Exec(ctx, `
		UPDATE patrons
		SET status = $2,
		    suspension_reason = $3,
		    suspended_at = $4,
		    suspension_lifted_at = $5,
		    updated_at = $6,
		    version = $7
		WHERE patron_id = $1 AND version = $8 AND status IN ('active', 'suspended')`,
		state.ID, string(state.Status), state.SuspensionReason, state.SuspendedAt,
		state.SuspensionLiftedAt, state.UpdatedAt, state.Version, expectedVersion,
	)
	if err != nil {
		return fmt.Errorf("update patron suspension: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return nil
}
