package persistence

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/encryption"
	"eventsalsa.dev/encryption/envelope"
	encpostgres "eventsalsa.dev/encryption/postgres"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/platform/crypto"
	"github.com/example/clinic-queue/services/backend/internal/platform/schemaiso"
)

// PatientStore executes state-based Patient commands inside explicit transactions.
type PatientStore struct {
	rwDB        schemaiso.TxBeginner
	env         *envelope.Envelope
	keyStore    *encpostgres.Store
	indexer     *BlindIndexer
	outbox      OutboxWriter
	invalidator KeyInvalidator
}

// NewPatientStore constructs a PatientStore.
func NewPatientStore(
	rwDB schemaiso.TxBeginner,
	env *envelope.Envelope,
	keyStore *encpostgres.Store,
	indexer *BlindIndexer,
	outbox OutboxWriter,
	invalidator KeyInvalidator,
) *PatientStore {
	return &PatientStore{
		rwDB:        rwDB,
		env:         env,
		keyStore:    keyStore,
		indexer:     indexer,
		outbox:      outbox,
		invalidator: invalidator,
	}
}

// Adapter returns a persistence.Adapter[domain.Patient, any] suitable for wrapping with trace.WrapStateAdapter.
func (s *PatientStore) Adapter() persistence.Adapter[domain.Patient, any] {
	return persistence.NewAdapter(func(ctx context.Context, id string, decide func(domain.Patient) ([]any, error)) error {
		erased := false
		err := schemaiso.InTx(ctx, s.rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			state, ver, loadErr := loadPatientForUpdate(txCtx, tx, id)
			if errors.Is(loadErr, persistence.ErrNotFound) {
				state, ver = domain.InitialPatient(id), 0
			} else if loadErr != nil {
				return loadErr
			}

			emitted, decErr := decide(state)
			if decErr != nil || len(emitted) == 0 {
				return decErr
			}

			next := state
			for _, ev := range emitted {
				next = domain.EvolvePatient(next, ev)
				switch e := ev.(type) {
				case eventsv1.PatientRegistered:
					if err := s.insertPatientTx(txCtx, tx, e); err != nil {
						return err
					}
				case eventsv1.PatientPersonalDataErased:
					if err := s.erasePatientTx(txCtx, tx, ver, e); err != nil {
						return err
					}
					erased = true
				default:
					return fmt.Errorf("unexpected patient event type %T", ev)
				}
			}
			_ = next
			return nil
		})
		if err == nil && erased && s.invalidator != nil {
			s.invalidator.Invalidate()
		}
		return err
	})
}

func loadPatientForUpdate(ctx context.Context, tx pgx.Tx, patientID string) (domain.Patient, int64, error) {
	var (
		p      domain.Patient
		status string
		ver    int64
	)
	err := tx.QueryRow(ctx, `
		SELECT patient_id, status, version, registered_at, erased_at
		FROM reception.patients
		WHERE patient_id = $1
		FOR UPDATE
	`, patientID).Scan(&p.PatientID, &status, &ver, &p.RegisteredAt, &p.ErasedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Patient{}, 0, persistence.ErrNotFound
	}
	if err != nil {
		return domain.Patient{}, 0, err
	}
	p.Status = domain.PatientStatus(status)
	return p, ver, nil
}

func (s *PatientStore) insertPatientTx(ctx context.Context, tx pgx.Tx, ev eventsv1.PatientRegistered) error {
	// CreateKey strictly during primary patient registration.
	key, err := s.keyStore.CreateKey(ctx, tx, PatientKeyScope, ev.PatientID)
	if err != nil {
		if errors.Is(err, encryption.ErrKeyExists) || errors.Is(err, encryption.ErrKeyConflict) {
			return persistence.ErrConcurrencyConflict
		}
		return fmt.Errorf("create patient encryption key: %w", err)
	}

	sessions := crypto.NewSessionCache(s.env)
	defer sessions.Close()
	sess, err := sessions.Open(ctx, key)
	if err != nil {
		return fmt.Errorf("open patient encryption session: %w", err)
	}

	aad, err := messaging.BuildAAD(ev.PatientID, "Patient", "reception")
	if err != nil {
		return err
	}

	fullNameCT, err := sess.Encrypt([]byte(ev.FullName), aad)
	if err != nil {
		return err
	}
	dobCT, err := sess.Encrypt([]byte(ev.DateOfBirth), aad)
	if err != nil {
		return err
	}
	phoneCT, err := sess.Encrypt([]byte(ev.ContactPhone), aad)
	if err != nil {
		return err
	}
	var emailCT []byte
	if ev.ContactEmail != nil && *ev.ContactEmail != "" {
		emailCT, err = sess.Encrypt([]byte(*ev.ContactEmail), aad)
		if err != nil {
			return err
		}
	}

	phoneBidx := s.indexer.PhoneHash(ev.ContactPhone)
	emailBidx := s.indexer.EmailHash(ev.ContactEmail)

	_, err = tx.Exec(ctx, `
		INSERT INTO reception.patients (
			patient_id, status, version,
			full_name, date_of_birth, contact_phone, contact_email,
			contact_phone_bidx, contact_email_bidx, registered_at
		) VALUES ($1, $2, 1, $3, $4, $5, $6, $7, $8, $9)
	`, ev.PatientID, string(domain.PatientStatusActive),
		fullNameCT, dobCT, phoneCT, emailCT,
		phoneBidx, emailBidx, ev.RegisteredAt.UTC())
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			if pgErr.ConstraintName == "idx_patients_contact_phone_bidx" || pgErr.ConstraintName == "idx_patients_contact_email_bidx" {
				return domain.ErrDuplicatePatientIdentity
			}
			return persistence.ErrConcurrencyConflict
		}
		return err
	}
	return nil
}

func (s *PatientStore) erasePatientTx(ctx context.Context, tx pgx.Tx, expectedVersion int64, ev eventsv1.PatientPersonalDataErased) error {
	if err := s.keyStore.DestroyKeys(ctx, tx, PatientKeyScope, ev.PatientID); err != nil {
		return fmt.Errorf("destroy patient encryption keys: %w", err)
	}
	tag, err := tx.Exec(ctx, `
		UPDATE reception.patients
		SET status = $2,
		    full_name = NULL,
		    date_of_birth = NULL,
		    contact_phone = NULL,
		    contact_email = NULL,
		    contact_phone_bidx = NULL,
		    contact_email_bidx = NULL,
		    erased_at = $3,
		    version = version + 1
		WHERE patient_id = $1 AND version = $4
	`, ev.PatientID, string(domain.PatientStatusErased), ev.ErasedAt.UTC(), expectedVersion)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return persistence.ErrConcurrencyConflict
	}
	return s.outbox.PublishPatientErased(ctx, tx, ev.PatientID, ev.ErasedAt.UTC())
}
