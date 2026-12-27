package projections

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"eventsalsa.dev/cqrs/messaging"
	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/hash"
	encpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	reccrypto "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/crypto"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// PatientDirectory maintains the inline reception.patient_directory lookup table.
// PII fields are stored exclusively as ciphertext; email_bidx holds the canonicalized HMAC blind index.
type PatientDirectory struct {
	codec    *persistence.EventCodec
	env      *envelope.Envelope
	keyStore *encpostgres.Store
	hasher   *hash.HMACHasher
}

var _ cqrspostgres.Projection = (*PatientDirectory)(nil)

// NewPatientDirectory constructs the patient_directory inline projection.
func NewPatientDirectory(
	codec *persistence.EventCodec,
	env *envelope.Envelope,
	keyStore *encpostgres.Store,
	hasher *hash.HMACHasher,
) *PatientDirectory {
	return &PatientDirectory{
		codec:    codec,
		env:      env,
		keyStore: keyStore,
		hasher:   hasher,
	}
}

// Handle applies PatientRegistered and PatientErased inline within the write transaction.
func (p *PatientDirectory) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches cqrspostgres.Projection
	ev, err := p.codec.DecodeSingle(ctx, tx, pe)
	if err != nil {
		return err
	}
	switch e := ev.(type) {
	case eventsv1.PatientRegistered:
		return p.onRegistered(ctx, tx, e, pe.StreamVersion)
	case eventsv1.PatientErased:
		return p.onErased(ctx, tx, e, pe.StreamVersion)
	default:
		return nil
	}
}

func (p *PatientDirectory) onRegistered(ctx context.Context, tx pgx.Tx, e eventsv1.PatientRegistered, version int64) error {
	sessions := reccrypto.NewSessionCache(p.env)
	defer sessions.Close()
	deps := reccrypto.CodecDeps{DBTX: tx, KeyStore: p.keyStore, Sessions: sessions}

	enc := func(field, val string) (string, error) {
		aad, err := messaging.BuildAAD(e.PatientID, "patient_directory."+field, persistence.SchemaName)
		if err != nil {
			return "", err
		}
		return reccrypto.EncryptString(ctx, deps, e.PatientID, val, aad)
	}
	fullNameCT, err := enc("full_name", e.FullName)
	if err != nil {
		return err
	}
	emailCT, err := enc("email", e.Email)
	if err != nil {
		return err
	}
	phoneCT, err := enc("phone", e.Phone)
	if err != nil {
		return err
	}
	dobCT, err := enc("date_of_birth", e.DateOfBirth)
	if err != nil {
		return err
	}
	bidx := reccrypto.HashEmail(p.hasher, e.Email)

	_, err = tx.Exec(ctx, `
		INSERT INTO reception.patient_directory (
			patient_id, full_name_ct, email_ct, phone_ct, date_of_birth_ct, email_bidx, erased, registered_at, stream_version
		) VALUES ($1, $2, $3, $4, $5, $6, FALSE, $7, $8)
		ON CONFLICT (patient_id) DO UPDATE SET
			full_name_ct = EXCLUDED.full_name_ct,
			email_ct = EXCLUDED.email_ct,
			phone_ct = EXCLUDED.phone_ct,
			date_of_birth_ct = EXCLUDED.date_of_birth_ct,
			email_bidx = EXCLUDED.email_bidx,
			erased = FALSE,
			registered_at = EXCLUDED.registered_at,
			stream_version = EXCLUDED.stream_version
		WHERE reception.patient_directory.stream_version < EXCLUDED.stream_version
	`, e.PatientID, fullNameCT, emailCT, phoneCT, dobCT, bidx, e.RegisteredAt.UTC(), version)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrDuplicatePatientEmail
		}
		return fmt.Errorf("upsert patient_directory: %w", err)
	}
	return nil
}

func (p *PatientDirectory) onErased(ctx context.Context, tx pgx.Tx, e eventsv1.PatientErased, version int64) error {
	_, err := tx.Exec(ctx, `
		UPDATE reception.patient_directory
		SET full_name_ct = NULL,
		    email_ct = NULL,
		    phone_ct = NULL,
		    date_of_birth_ct = NULL,
		    email_bidx = NULL,
		    erased = TRUE,
		    erased_at = $2,
		    stream_version = $3
		WHERE patient_id = $1 AND stream_version < $3
	`, e.PatientID, e.ErasedAt.UTC(), version)
	if err != nil {
		return fmt.Errorf("scrub patient_directory: %w", err)
	}
	return nil
}
