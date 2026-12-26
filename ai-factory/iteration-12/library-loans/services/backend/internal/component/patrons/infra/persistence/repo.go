package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpg "eventsalsa.dev/encryption/postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	events "github.com/example/library-loans/services/backend/internal/component/patrons/domain/events/v1"
	patronseventsv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/events/v1"
	patronsqueriesv1 "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
)

const ScopePatronContact = "patron_contact"

// OutboxWriter writes integration contract messages inside an active pgx.Tx.
type OutboxWriter interface {
	PublishTx(ctx context.Context, tx pgx.Tx, topic string, msgType string, bc string, eventID string, payload []byte) error
}

type Repo struct {
	pool           *pgxpool.Pool
	keyStore       *encpg.Store
	env            *envelope.Envelope
	bidxHasher     *hash.HMACHasher
	outbox         OutboxWriter
	invalidateFunc func()
}

func NewRepo(
	pool *pgxpool.Pool,
	keyStore *encpg.Store,
	env *envelope.Envelope,
	bidxHasher *hash.HMACHasher,
	outbox OutboxWriter,
	invalidateFunc func(),
) *Repo {
	return &Repo{
		pool:           pool,
		keyStore:       keyStore,
		env:            env,
		bidxHasher:     bidxHasher,
		outbox:         outbox,
		invalidateFunc: invalidateFunc,
	}
}

func fieldAAD(patronID, field string) []byte {
	return []byte(ScopePatronContact + ":" + patronID + ":" + field)
}

func (r *Repo) emailBlindIndex(email string) *string {
	canon := domain.CanonicalizeEmail(email)
	if canon == "" {
		return nil
	}
	h := r.bidxHasher.Hash(canon)
	return &h
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (r *Repo) Adapter() persistence.Adapter[domain.Patron, any] {
	return persistence.NewAdapter(
		func(ctx context.Context, id string, decide func(state domain.Patron) ([]any, error)) error {
			var destroyed bool
			err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
				state, expectedVersion, err := r.loadTx(ctx, tx, id)
				if err != nil && !errors.Is(err, persistence.ErrNotFound) {
					return err
				}
				if errors.Is(err, persistence.ErrNotFound) {
					state = domain.InitialPatron(id)
					expectedVersion = 0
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
					next = domain.EvolvePatron(next, ev)
				}

				for _, ev := range emitted {
					if err := r.applyEventTx(ctx, tx, expectedVersion, next, ev); err != nil {
						return err
					}
					if _, isErased := ev.(events.PatronErased); isErased {
						destroyed = true
					}
					expectedVersion++
				}
				return nil
			})
			if err != nil {
				return err
			}
			if destroyed && r.invalidateFunc != nil {
				r.invalidateFunc()
			}
			return nil
		},
	)
}

func (r *Repo) loadTx(ctx context.Context, tx pgx.Tx, id string) (domain.Patron, int64, error) {
	var (
		p         domain.Patron
		emailCT   *string
		phoneCT   *string
		addressCT *string
		erasedAt  *time.Time
	)
	err := tx.QueryRow(ctx, `
		SELECT patron_id, full_name, email_ciphertext, phone_ciphertext, address_ciphertext,
		       erased, suspended, suspension_reason, unpaid_cents, registered_at, erased_at, version
		FROM patrons.patrons
		WHERE patron_id = $1
		FOR UPDATE
	`, id).Scan(
		&p.ID, &p.FullName, &emailCT, &phoneCT, &addressCT,
		&p.Erased, &p.Suspended, &p.SuspensionReason, &p.UnpaidCents, &p.RegisteredAt, &erasedAt, &p.Version,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Patron{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Patron{}, 0, fmt.Errorf("load patron: %w", err)
	}
	if erasedAt != nil {
		p.ErasedAt = *erasedAt
	}
	return p, p.Version, nil
}

func (r *Repo) applyEventTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, next domain.Patron, ev any) error {
	switch e := ev.(type) {
	case events.PatronRegistered:
		key, err := r.keyStore.CreateKey(ctx, tx, ScopePatronContact, e.PatronID)
		if err != nil {
			if errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrPatronErased
			}
			if errors.Is(err, encryption.ErrKeyExists) {
				return persistence.ErrConcurrencyConflict
			}
			return fmt.Errorf("create patron dek: %w", err)
		}
		emailCT, err := r.env.EncryptString(ctx, key, e.Email, fieldAAD(e.PatronID, "email"))
		if err != nil {
			return fmt.Errorf("encrypt email: %w", err)
		}
		phoneCT, err := r.env.EncryptString(ctx, key, e.Phone, fieldAAD(e.PatronID, "phone"))
		if err != nil {
			return fmt.Errorf("encrypt phone: %w", err)
		}
		addrCT, err := r.env.EncryptString(ctx, key, e.Address, fieldAAD(e.PatronID, "address"))
		if err != nil {
			return fmt.Errorf("encrypt address: %w", err)
		}
		bidx := r.emailBlindIndex(e.Email)

		now := time.Now().UTC()
		_, err = tx.Exec(ctx, `
			INSERT INTO patrons.patrons (
				patron_id, full_name, email_ciphertext, phone_ciphertext, address_ciphertext,
				email_bidx, erased, registered_at, erased_at, version
			) VALUES ($1, $2, $3, $4, $5, $6, FALSE, $7, NULL, $8)
		`, e.PatronID, e.FullName, emailCT, phoneCT, addrCT, bidx, now, next.Version)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrEmailAlreadyExists
			}
			return fmt.Errorf("insert patron: %w", err)
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO patrons.patron_directory (
				patron_id, full_name, email_ciphertext, phone_ciphertext, address_ciphertext,
				email_bidx, erased, registered_at, erased_at
			) VALUES ($1, $2, $3, $4, $5, $6, FALSE, $7, NULL)
		`, e.PatronID, e.FullName, emailCT, phoneCT, addrCT, bidx, now)
		if err != nil {
			return fmt.Errorf("insert patron_directory: %w", err)
		}

		if r.outbox != nil {
			payload, err := proto.Marshal(&patronseventsv1.PatronRegistered{
				PatronId:   e.PatronID,
				OccurredAt: timestamppb.New(now),
			})
			if err != nil {
				return fmt.Errorf("marshal PatronRegistered contract: %w", err)
			}
			if err := r.outbox.PublishTx(ctx, tx, patronseventsv1.TopicPatronRegistered, "PatronRegistered", "patrons", e.PatronID, payload); err != nil {
				return fmt.Errorf("publish PatronRegistered contract: %w", err)
			}
		}
		return nil

	case events.PatronContactUpdated:
		key, err := r.keyStore.GetActiveKey(ctx, tx, ScopePatronContact, e.PatronID)
		if err != nil {
			if errors.Is(err, encryption.ErrKeyNotFound) || errors.Is(err, encryption.ErrKeyDestroyed) {
				return domain.ErrPatronErased
			}
			return fmt.Errorf("get active patron dek: %w", err)
		}
		emailCT, err := r.env.EncryptString(ctx, key, e.Email, fieldAAD(e.PatronID, "email"))
		if err != nil {
			return fmt.Errorf("encrypt email: %w", err)
		}
		phoneCT, err := r.env.EncryptString(ctx, key, e.Phone, fieldAAD(e.PatronID, "phone"))
		if err != nil {
			return fmt.Errorf("encrypt phone: %w", err)
		}
		addrCT, err := r.env.EncryptString(ctx, key, e.Address, fieldAAD(e.PatronID, "address"))
		if err != nil {
			return fmt.Errorf("encrypt address: %w", err)
		}
		bidx := r.emailBlindIndex(e.Email)

		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET email_ciphertext = $2, phone_ciphertext = $3, address_ciphertext = $4,
			    email_bidx = $5, version = $6
			WHERE patron_id = $1 AND version = $7 AND erased = FALSE
		`, e.PatronID, emailCT, phoneCT, addrCT, bidx, next.Version, expectedVersion)
		if err != nil {
			if isUniqueViolation(err) {
				return domain.ErrEmailAlreadyExists
			}
			return fmt.Errorf("update patron contact: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}

		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_directory
			SET email_ciphertext = $2, phone_ciphertext = $3, address_ciphertext = $4, email_bidx = $5
			WHERE patron_id = $1
		`, e.PatronID, emailCT, phoneCT, addrCT, bidx)
		if err != nil {
			return fmt.Errorf("update patron_directory: %w", err)
		}
		return nil

	case events.PatronErased:
		if err := r.keyStore.DestroyKeys(ctx, tx, ScopePatronContact, e.PatronID); err != nil {
			return fmt.Errorf("destroy patron dek: %w", err)
		}
		now := time.Now().UTC()
		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET email_ciphertext = NULL, phone_ciphertext = NULL, address_ciphertext = NULL,
			    email_bidx = NULL, erased = TRUE, erased_at = $2, version = $3
			WHERE patron_id = $1 AND version = $4
		`, e.PatronID, now, next.Version, expectedVersion)
		if err != nil {
			return fmt.Errorf("erase patron: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}

		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_directory
			SET email_ciphertext = NULL, phone_ciphertext = NULL, address_ciphertext = NULL,
			    email_bidx = NULL, erased = TRUE, erased_at = $2
			WHERE patron_id = $1
		`, e.PatronID, now)
		if err != nil {
			return fmt.Errorf("erase patron_directory: %w", err)
		}

		if r.outbox != nil {
			payload, err := proto.Marshal(&patronseventsv1.PatronErased{
				PatronId:   e.PatronID,
				OccurredAt: timestamppb.New(now),
			})
			if err != nil {
				return fmt.Errorf("marshal PatronErased contract: %w", err)
			}
			if err := r.outbox.PublishTx(ctx, tx, patronseventsv1.TopicPatronErased, "PatronErased", "patrons", e.PatronID, payload); err != nil {
				return fmt.Errorf("publish PatronErased contract: %w", err)
			}
		}
		return nil
	case events.PatronSuspended:
		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET suspended = TRUE, suspension_reason = $2, unpaid_cents = $3, version = $4
			WHERE patron_id = $1 AND version = $5
		`, e.PatronID, e.Reason, e.UnpaidCents, next.Version, expectedVersion)
		if err != nil {
			return fmt.Errorf("suspend patron: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_directory
			SET suspended = TRUE, suspension_reason = $2, unpaid_cents = $3
			WHERE patron_id = $1
		`, e.PatronID, e.Reason, e.UnpaidCents)
		return err

	case events.PatronSuspensionLifted:
		tag, err := tx.Exec(ctx, `
			UPDATE patrons.patrons
			SET suspended = FALSE, suspension_reason = '', version = $2
			WHERE patron_id = $1 AND version = $3
		`, e.PatronID, next.Version, expectedVersion)
		if err != nil {
			return fmt.Errorf("lift patron suspension: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return persistence.ErrConcurrencyConflict
		}
		_, err = tx.Exec(ctx, `
			UPDATE patrons.patron_directory
			SET suspended = FALSE, suspension_reason = ''
			WHERE patron_id = $1
		`, e.PatronID)
		return err
	default:
		return fmt.Errorf("unsupported patron event %T", ev)
	}
}

func (r *Repo) GetPatron(ctx context.Context, patronID string) (*patronsqueriesv1.PatronView, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	return r.scanPatronViewTx(ctx, tx, `
		SELECT patron_id, full_name, email_ciphertext, phone_ciphertext, address_ciphertext,
		       erased, suspended, suspension_reason, unpaid_cents, registered_at, erased_at
		FROM patrons.patron_directory
		WHERE patron_id = $1
	`, patronID)
}

func (r *Repo) GetPatronByEmail(ctx context.Context, email string) (*patronsqueriesv1.PatronView, error) {
	bidx := r.emailBlindIndex(email)
	if bidx == nil {
		return nil, domain.ErrPatronNotFound
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	return r.scanPatronViewTx(ctx, tx, `
		SELECT patron_id, full_name, email_ciphertext, phone_ciphertext, address_ciphertext,
		       erased, suspended, suspension_reason, unpaid_cents, registered_at, erased_at
		FROM patrons.patron_directory
		WHERE email_bidx = $1
	`, *bidx)
}

func (r *Repo) scanPatronViewTx(ctx context.Context, tx pgx.Tx, query string, arg any) (*patronsqueriesv1.PatronView, error) {
	var (
		view         patronsqueriesv1.PatronView
		emailCT      *string
		phoneCT      *string
		addressCT    *string
		registeredAt time.Time
		erasedAt     *time.Time
	)
	err := tx.QueryRow(ctx, query, arg).Scan(
		&view.PatronId, &view.FullName, &emailCT, &phoneCT, &addressCT,
		&view.Erased, &view.Suspended, &view.SuspensionReason, &view.UnpaidCents, &registeredAt, &erasedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPatronNotFound
	}
	if err != nil {
		return nil, err
	}
	view.RegisteredAt = timestamppb.New(registeredAt)
	if erasedAt != nil {
		view.ErasedAt = timestamppb.New(*erasedAt)
	}
	if !view.Erased {
		key, err := r.keyStore.GetActiveKey(ctx, tx, ScopePatronContact, view.PatronId)
		if errors.Is(err, encryption.ErrKeyNotFound) {
			return &view, nil
		}
		if err != nil {
			return nil, fmt.Errorf("get patron dek: %w", err)
		}
		sess, err := r.env.OpenSession(ctx, key)
		if err != nil {
			return nil, fmt.Errorf("open decrypt session: %w", err)
		}
		defer sess.Close()
		if emailCT != nil {
			pt, err := sess.DecryptString(*emailCT, fieldAAD(view.PatronId, "email"))
			if err != nil {
				return nil, fmt.Errorf("decrypt email: %w", err)
			}
			view.Email = pt
		}
		if phoneCT != nil {
			pt, err := sess.DecryptString(*phoneCT, fieldAAD(view.PatronId, "phone"))
			if err != nil {
				return nil, fmt.Errorf("decrypt phone: %w", err)
			}
			view.Phone = pt
		}
		if addressCT != nil {
			pt, err := sess.DecryptString(*addressCT, fieldAAD(view.PatronId, "address"))
			if err != nil {
				return nil, fmt.Errorf("decrypt address: %w", err)
			}
			view.Address = pt
		}
	}
	return &view, nil
}
