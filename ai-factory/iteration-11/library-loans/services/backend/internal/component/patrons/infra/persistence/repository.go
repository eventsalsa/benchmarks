package persistence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	"eventsalsa.dev/encryption/kek"
	encpg "eventsalsa.dev/encryption/postgres"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	eventsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
	"github.com/example/library-loans/services/backend/internal/component/patrons/public"
)

const EncryptionScope = "patron_contact"

type OutboxPublishFunc func(ctx context.Context, tx pgx.Tx, topic, bc, msgType, eventID string, payload any) error

type PatronRepository struct {
	pool           *pgxpool.Pool
	keyStore       *encpg.Store
	env            *envelope.Envelope
	cachingKeyring *kek.CachingKeyring
	emailHasher    *hash.HMACHasher
	outbox         OutboxPublishFunc
}

func NewPatronRepository(
	pool *pgxpool.Pool,
	keyStore *encpg.Store,
	env *envelope.Envelope,
	cachingKeyring *kek.CachingKeyring,
	emailHasher *hash.HMACHasher,
	outbox OutboxPublishFunc,
) *PatronRepository {
	return &PatronRepository{
		pool:           pool,
		keyStore:       keyStore,
		env:            env,
		cachingKeyring: cachingKeyring,
		emailHasher:    emailHasher,
		outbox:         outbox,
	}
}

func canonicalEmail(email string) string {
	return strings.TrimSpace(strings.ToLower(email))
}

func (r *PatronRepository) hashEmail(email string) ([]byte, error) {
	c := canonicalEmail(email)
	if c == "" {
		return nil, nil
	}
	digest := r.emailHasher.Hash(c)
	return []byte(digest), nil
}

func encryptOptional(sess *envelope.Session, plaintext string) ([]byte, error) {
	if plaintext == "" {
		return nil, nil
	}
	return sess.Encrypt([]byte(plaintext), nil)
}

func decryptOptional(sess *envelope.Session, ciphertext []byte) (string, error) {
	if len(ciphertext) == 0 {
		return "", nil
	}
	pt, err := sess.Decrypt(ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(pt), nil
}

func (r *PatronRepository) loadForUpdate(ctx context.Context, tx pgx.Tx, patronID string) (domain.Patron, error) {
	var p domain.Patron
	var status string
	var suspensionReason string
	err := tx.QueryRow(ctx, `
		SELECT patron_id, full_name, status, suspension_reason, version, registered_at, updated_at, erased_at
		FROM patrons.patrons
		WHERE patron_id = $1
		FOR UPDATE
	`, patronID).Scan(&p.ID, &p.FullName, &status, &suspensionReason, &p.Version, &p.RegisteredAt, &p.UpdatedAt, &p.ErasedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.InitialPatron(patronID), nil
		}
		return domain.Patron{}, err
	}
	p.Status = domain.Status(status)
	p.SuspensionReason = suspensionReason
	return p, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *PatronRepository) Register(ctx context.Context, cmd public.RegisterPatron) error {
	now := time.Now().UTC()
	patronID := cmd.PatronID
	if patronID == "" {
		patronID = uuid.NewString()
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		state := domain.InitialPatron(patronID)
		events, err := domain.Register(state, cmd.FullName, cmd.Email, cmd.Phone, cmd.Address, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.PatronRegistered)

		emailBidx, err := r.hashEmail(ev.Email)
		if err != nil {
			return err
		}

		encKey, err := r.keyStore.CreateKey(ctx, tx, EncryptionScope, patronID)
		if err != nil {
			if errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrPatronErased
			}
			return fmt.Errorf("create patron key: %w", err)
		}
		sess, err := r.env.OpenSession(ctx, encKey)
		if err != nil {
			return fmt.Errorf("open session: %w", err)
		}
		defer sess.Close()

		emailEnc, err := encryptOptional(sess, ev.Email)
		if err != nil {
			return err
		}
		phoneEnc, err := encryptOptional(sess, ev.Phone)
		if err != nil {
			return err
		}
		addrEnc, err := encryptOptional(sess, ev.Address)
		if err != nil {
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO patrons.patrons
				(patron_id, full_name, status, email_enc, phone_enc, address_enc, email_bidx, suspension_reason, version, registered_at, updated_at)
			VALUES ($1, $2, 'active', $3, $4, $5, $6, '', 1, $7, $7)
		`, patronID, ev.FullName, emailEnc, phoneEnc, addrEnc, emailBidx, ev.RegisteredAt)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrDuplicateEmail
			}
			return err
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO patrons.patron_directory
				(patron_id, full_name, status, email_enc, phone_enc, address_enc, suspension_reason, registered_at, updated_at)
			VALUES ($1, $2, 'active', $3, $4, $5, '', $6, $6)
		`, patronID, ev.FullName, emailEnc, phoneEnc, addrEnc, ev.RegisteredAt)
		if err != nil {
			return err
		}

		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicPatronRegistered, "patrons", "PatronRegistered", uuid.NewString(), public.PatronStatusContract{
				PatronID:   patronID,
				Status:     string(domain.StatusActive),
				OccurredAt: ev.RegisteredAt,
			})
		}
		return nil
	})
}

func (r *PatronRepository) UpdateContact(ctx context.Context, cmd public.UpdatePatronContact) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		state, err := r.loadForUpdate(ctx, tx, cmd.PatronID)
		if err != nil {
			return err
		}
		events, err := domain.UpdateContact(state, cmd.Email, cmd.Phone, cmd.Address, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.PatronContactUpdated)

		encKey, err := r.keyStore.GetActiveKey(ctx, tx, EncryptionScope, cmd.PatronID)
		if err != nil {
			if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrPatronErased
			}
			return fmt.Errorf("get active patron key: %w", err)
		}
		sess, err := r.env.OpenSession(ctx, encKey)
		if err != nil {
			return fmt.Errorf("open session: %w", err)
		}
		defer sess.Close()

		emailEnc, err := encryptOptional(sess, ev.Email)
		if err != nil {
			return err
		}
		phoneEnc, err := encryptOptional(sess, ev.Phone)
		if err != nil {
			return err
		}
		addrEnc, err := encryptOptional(sess, ev.Address)
		if err != nil {
			return err
		}
		emailBidx, err := r.hashEmail(ev.Email)
		if err != nil {
			return err
		}

		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET email_enc = $2, phone_enc = $3, address_enc = $4, email_bidx = $5, version = version + 1, updated_at = $6
			WHERE patron_id = $1 AND version = $7
		`, cmd.PatronID, emailEnc, phoneEnc, addrEnc, emailBidx, ev.UpdatedAt, state.Version)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrDuplicateEmail
			}
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrPatronNotFound
		}

		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_directory
			SET email_enc = $2, phone_enc = $3, address_enc = $4, updated_at = $5
			WHERE patron_id = $1
		`, cmd.PatronID, emailEnc, phoneEnc, addrEnc, ev.UpdatedAt)
		return err
	})
}

func (r *PatronRepository) Suspend(ctx context.Context, cmd public.SuspendPatron) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		state, err := r.loadForUpdate(ctx, tx, cmd.PatronID)
		if err != nil {
			return err
		}
		events, err := domain.Suspend(state, cmd.Reason, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.PatronSuspended)

		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET status = 'suspended', suspension_reason = $2, version = version + 1, updated_at = $3
			WHERE patron_id = $1 AND version = $4
		`, cmd.PatronID, ev.Reason, ev.SuspendedAt, state.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrPatronNotFound
		}
		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_directory
			SET status = 'suspended', suspension_reason = $2, updated_at = $3
			WHERE patron_id = $1
		`, cmd.PatronID, ev.Reason, ev.SuspendedAt)
		if err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicPatronSuspended, "patrons", "PatronSuspended", uuid.NewString(), public.PatronStatusContract{
				PatronID:   cmd.PatronID,
				Status:     string(domain.StatusSuspended),
				OccurredAt: ev.SuspendedAt,
			})
		}
		return nil
	})
}

func (r *PatronRepository) Reactivate(ctx context.Context, cmd public.ReactivatePatron) error {
	now := time.Now().UTC()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		state, err := r.loadForUpdate(ctx, tx, cmd.PatronID)
		if err != nil {
			return err
		}
		events, err := domain.Reactivate(state, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.PatronReactivated)

		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET status = 'active', suspension_reason = '', version = version + 1, updated_at = $2
			WHERE patron_id = $1 AND version = $3
		`, cmd.PatronID, ev.ReactivatedAt, state.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrPatronNotFound
		}
		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_directory
			SET status = 'active', suspension_reason = '', updated_at = $2
			WHERE patron_id = $1
		`, cmd.PatronID, ev.ReactivatedAt)
		if err != nil {
			return err
		}
		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicPatronReactivated, "patrons", "PatronReactivated", uuid.NewString(), public.PatronStatusContract{
				PatronID:   cmd.PatronID,
				Status:     string(domain.StatusActive),
				OccurredAt: ev.ReactivatedAt,
			})
		}
		return nil
	})
}

func (r *PatronRepository) Erase(ctx context.Context, cmd public.ErasePatron) error {
	now := time.Now().UTC()
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		state, err := r.loadForUpdate(ctx, tx, cmd.PatronID)
		if err != nil {
			return err
		}
		events, err := domain.Erase(state, now)
		if err != nil {
			return err
		}
		ev := events[0].(eventsv1.PatronErased)

		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET status = 'erased',
			    email_enc = NULL,
			    phone_enc = NULL,
			    address_enc = NULL,
			    email_bidx = NULL,
			    suspension_reason = '',
			    version = version + 1,
			    updated_at = $2,
			    erased_at = $2
			WHERE patron_id = $1 AND version = $3
		`, cmd.PatronID, ev.ErasedAt, state.Version)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrPatronNotFound
		}
		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_directory
			SET status = 'erased',
			    email_enc = NULL,
			    phone_enc = NULL,
			    address_enc = NULL,
			    suspension_reason = '',
			    updated_at = $2,
			    erased_at = $2
			WHERE patron_id = $1
		`, cmd.PatronID, ev.ErasedAt)
		if err != nil {
			return err
		}

		if err := r.keyStore.DestroyKeys(ctx, tx, EncryptionScope, cmd.PatronID); err != nil {
			return fmt.Errorf("destroy patron keys: %w", err)
		}

		if r.outbox != nil {
			return r.outbox(ctx, tx, public.TopicPatronErased, "patrons", "PatronErased", uuid.NewString(), public.PatronStatusContract{
				PatronID:   cmd.PatronID,
				Status:     string(domain.StatusErased),
				OccurredAt: ev.ErasedAt,
			})
		}
		return nil
	})
	if err == nil && r.cachingKeyring != nil {
		r.cachingKeyring.Invalidate()
	}
	return err
}
