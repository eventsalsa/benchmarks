package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// PatientsProjection maintains reception.patients inline in the write transaction.
// Personal fields are stored strictly encrypted; PatientErased scrubs ciphertext and email_bidx to NULL.
type PatientsProjection struct {
	codec  *persistence.EventCodec
	crypto *persistence.Crypto
}

// NewPatientsProjection constructs PatientsProjection.
func NewPatientsProjection(codec *persistence.EventCodec, crypto *persistence.Crypto) *PatientsProjection {
	return &PatientsProjection{codec: codec, crypto: crypto}
}

// Name returns the projection name used by choreography tracing.
func (p *PatientsProjection) Name() string { return "patients" }

// Handle applies PatientRegistered and PatientErased to reception.patients.
func (p *PatientsProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.EventType != "PatientRegistered" && pe.EventType != "PatientErased" {
		return nil
	}
	ev, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return fmt.Errorf("patients projection decode: %w", err)
	}
	switch e := ev.(type) {
	case eventsv1.PatientRegistered:
		sessions := persistence.NewSessionCache(p.crypto.KeyStore, p.crypto.Env)
		defer sessions.Close()
		pid := e.PatientID.String()

		nameEnc, err := p.crypto.EncryptBytes(ctx, tx, sessions, pid, "full_name", e.FullName)
		if err != nil {
			return err
		}
		emailEnc, err := p.crypto.EncryptBytes(ctx, tx, sessions, pid, "email", e.Email)
		if err != nil {
			return err
		}
		phoneEnc, err := p.crypto.EncryptBytes(ctx, tx, sessions, pid, "phone", e.Phone)
		if err != nil {
			return err
		}
		dobEnc, err := p.crypto.EncryptBytes(ctx, tx, sessions, pid, "date_of_birth", e.DateOfBirth)
		if err != nil {
			return err
		}
		bidx := p.crypto.BlindIndex(domain.CanonicalizeEmail(e.Email))

		_, err = tx.Exec(ctx, `
			INSERT INTO reception.patients (
				patient_id, version, full_name_enc, email_enc, phone_enc, date_of_birth_enc, email_bidx, erased, registered_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, FALSE, $8)
			ON CONFLICT (patient_id) DO UPDATE SET
				version = EXCLUDED.version,
				full_name_enc = EXCLUDED.full_name_enc,
				email_enc = EXCLUDED.email_enc,
				phone_enc = EXCLUDED.phone_enc,
				date_of_birth_enc = EXCLUDED.date_of_birth_enc,
				email_bidx = EXCLUDED.email_bidx,
				registered_at = EXCLUDED.registered_at
			WHERE reception.patients.version < EXCLUDED.version
		`, e.PatientID, pe.StreamVersion, nameEnc, emailEnc, phoneEnc, dobEnc, bidx, e.RegisteredAt)
		return err

	case eventsv1.PatientErased:
		_, err = tx.Exec(ctx, `
			UPDATE reception.patients
			SET version = $2,
				full_name_enc = NULL,
				email_enc = NULL,
				phone_enc = NULL,
				date_of_birth_enc = NULL,
				email_bidx = NULL,
				erased = TRUE,
				erasure_reason = $3,
				erased_at = $4
			WHERE patient_id = $1 AND version < $2
		`, e.PatientID, pe.StreamVersion, e.Reason, e.ErasedAt)
		if err != nil {
			return err
		}
		// Scrub live queue entry reason_for_visit ciphertext for this patient atomically.
		_, err = tx.Exec(ctx, `
			UPDATE reception.queue_entries
			SET reason_for_visit_enc = NULL
			WHERE patient_id = $1
		`, e.PatientID)
		return err
	}
	return nil
}

var _ cqrspostgres.Projection = (*PatientsProjection)(nil)
