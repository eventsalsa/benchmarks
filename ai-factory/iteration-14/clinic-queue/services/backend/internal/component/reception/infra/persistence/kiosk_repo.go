package persistence

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/persistence"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
)

// KioskAdapterWrapper optionally decorates a KioskCredential persistence.Adapter.
type KioskAdapterWrapper func(persistence.Adapter[domain.KioskCredential, any]) persistence.Adapter[domain.KioskCredential, any]

// KioskCredentialStore executes state-based KioskCredential commands inside explicit transactions
// through real persistence.Adapter seams.
type KioskCredentialStore struct {
	rwDB        schemaiso.TxBeginner
	pepper      []byte
	wrapAdapter KioskAdapterWrapper
}

// NewKioskCredentialStore constructs a KioskCredentialStore using a dedicated HMAC pepper.
func NewKioskCredentialStore(rwDB schemaiso.TxBeginner, pepper []byte, wrappers ...KioskAdapterWrapper) *KioskCredentialStore {
	cp := make([]byte, len(pepper))
	copy(cp, pepper)
	var wrap KioskAdapterWrapper
	if len(wrappers) > 0 {
		wrap = wrappers[0]
	}
	return &KioskCredentialStore{rwDB: rwDB, pepper: cp, wrapAdapter: wrap}
}

func (s *KioskCredentialStore) wrap(a persistence.Adapter[domain.KioskCredential, any]) persistence.Adapter[domain.KioskCredential, any] {
	if s.wrapAdapter != nil {
		return s.wrapAdapter(a)
	}
	return a
}

// HashSecret computes a non-reversible HMAC-SHA256 verifier for a kiosk credential secret.
func (s *KioskCredentialStore) HashSecret(secret string) []byte {
	mac := hmac.New(sha256.New, s.pepper)
	_, _ = mac.Write([]byte("kiosk-cred-v1:" + secret))
	return mac.Sum(nil)
}

// Adapter returns a persistence.Adapter[domain.KioskCredential, any] for VerifyKioskCredential.
func (s *KioskCredentialStore) Adapter() persistence.Adapter[domain.KioskCredential, any] {
	return s.wrap(persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.KioskCredential) ([]any, error)) error {
		return schemaiso.InTx(ctx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, loadErr := loadKioskCredentialForUpdate(txCtx, tx, id)
			if errors.Is(loadErr, persistence.ErrNotFound) {
				state, ver = domain.InitialKioskCredential(id), 0
			} else if loadErr != nil {
				return loadErr
			}
			emitted, decErr := decide(state)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			for _, ev := range emitted {
				if err := applyKioskEventTx(txCtx, tx, ver, ev, state.SecretHash); err != nil {
					return err
				}
			}
			return nil
		})
	}))
}

// Issue persists a new kiosk credential through the store's persistence.Adapter seam.
func (s *KioskCredentialStore) Issue(ctx context.Context, cmd domain.IssueKioskCredential) error {
	adapter := s.wrap(persistence.NewAdapter(func(execCtx context.Context, id string, decide func(domain.KioskCredential) ([]any, error)) error {
		return schemaiso.InTx(execCtx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			state, _, loadErr := loadKioskCredentialForUpdate(txCtx, tx, id)
			if errors.Is(loadErr, persistence.ErrNotFound) {
				state = domain.InitialKioskCredential(id)
			} else if loadErr != nil {
				return loadErr
			}
			emitted, decErr := decide(state)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}
			for _, ev := range emitted {
				if err := applyKioskEventTx(txCtx, tx, 0, ev, cmd.SecretHash); err != nil {
					return err
				}
			}
			return nil
		})
	}))
	h, err := persistence.NewCommandHandler(
		adapter,
		func(c domain.IssueKioskCredential) string { return c.CredentialID },
		domain.DecideIssueKioskCredential,
	)
	if err != nil {
		return err
	}
	return h.Handle(ctx, cmd)
}

func loadKioskCredentialForUpdate(ctx context.Context, tx pgx.Tx, credentialID string) (domain.KioskCredential, int64, error) {
	var (
		c      domain.KioskCredential
		status string
		ver    int64
	)
	err := tx.QueryRow(ctx, `
		SELECT credential_id, kiosk_id, label, secret_hash, status, expires_at, issued_at, last_verified_at, version
		FROM reception.kiosk_credentials
		WHERE credential_id = $1
		FOR UPDATE
	`, credentialID).Scan(
		&c.CredentialID, &c.KioskID, &c.Label, &c.SecretHash,
		&status, &c.ExpiresAt, &c.IssuedAt, &c.LastVerifiedAt, &ver,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.KioskCredential{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.KioskCredential{}, 0, err
	}
	c.Status = domain.KioskCredentialStatus(status)
	return c, ver, nil
}

func applyKioskEventTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, ev any, secretHash []byte) error {
	switch e := ev.(type) {
	case eventsv1.KioskCredentialIssued:
		_, err := tx.Exec(ctx, `
			INSERT INTO reception.kiosk_credentials (
				credential_id, kiosk_id, label, secret_hash, status, expires_at, issued_at, version
			) VALUES ($1, $2, $3, $4, $5, $6, $7, 1)
		`, e.CredentialID, e.KioskID, e.Label, secretHash, string(domain.KioskCredentialStatusActive), e.ExpiresAt.UTC(), e.IssuedAt.UTC())
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return persistence.ErrConcurrencyConflict
			}
			return err
		}
		return nil
	case eventsv1.KioskCredentialVerified:
		tag, err := tx.Exec(ctx, `
			UPDATE reception.kiosk_credentials
			SET last_verified_at = $2, version = version + 1
			WHERE credential_id = $1 AND version = $3
		`, e.CredentialID, e.VerifiedAt.UTC(), expectedVersion)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		return nil
	default:
		return fmt.Errorf("unexpected kiosk credential event type %T", ev)
	}
}
