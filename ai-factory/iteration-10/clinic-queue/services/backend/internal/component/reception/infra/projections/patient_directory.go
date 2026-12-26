package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/clinic-queue/backend/internal/component/reception/domain"
	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	"github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
)

// PatientDirectoryProjection updates reception.patient_directory inline inside the write tx.
func PatientDirectoryProjection(crypto *persistence.CryptoDeps, fc *persistence.Codec[*persistence.SessionCache]) cqrspostgres.Projection {
	return cqrspostgres.ProjectionFunc(func(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
		if pe.StreamType != persistence.StreamTypePatient {
			return nil
		}
		sc := crypto.NewSessionCache(tx)
		defer sc.Close()

		ev, err := fc.Decode(ctx, sc, pe)
		if err != nil {
			return fmt.Errorf("patient_directory: decode %s: %w", pe.EventType, err)
		}

		switch e := ev.(type) {
		case v1.PatientRegistered:
			pid := e.PatientID.String()
			fullNameEnc, _, err := sc.EncryptBytes(ctx, persistence.KeyScopePatient, pid, "pd.full_name", []byte(e.FullName))
			if err != nil {
				return err
			}
			emailEnc, _, err := sc.EncryptBytes(ctx, persistence.KeyScopePatient, pid, "pd.email", []byte(e.Email))
			if err != nil {
				return err
			}
			phoneEnc, _, err := sc.EncryptBytes(ctx, persistence.KeyScopePatient, pid, "pd.phone", []byte(e.Phone))
			if err != nil {
				return err
			}
			dobEnc, _, err := sc.EncryptBytes(ctx, persistence.KeyScopePatient, pid, "pd.dob", []byte(e.DateOfBirth))
			if err != nil {
				return err
			}
			emailBidx := crypto.Hasher.Hash(domain.CanonicalizeEmail(e.Email))
			_, err = tx.Exec(ctx, `
				INSERT INTO reception.patient_directory (
					patient_id, full_name_enc, email_enc, phone_enc, date_of_birth_enc,
					email_bidx, erased, registered_at, version
				) VALUES ($1, $2, $3, $4, $5, $6, FALSE, $7, $8)
				ON CONFLICT (patient_id) DO UPDATE SET
					full_name_enc = EXCLUDED.full_name_enc,
					email_enc = EXCLUDED.email_enc,
					phone_enc = EXCLUDED.phone_enc,
					date_of_birth_enc = EXCLUDED.date_of_birth_enc,
					email_bidx = EXCLUDED.email_bidx,
					version = EXCLUDED.version
				WHERE reception.patient_directory.version < EXCLUDED.version
			`, e.PatientID.String(), fullNameEnc, emailEnc, phoneEnc, dobEnc, emailBidx, e.RegisteredAt, pe.StreamVersion)
			return err

		case v1.PatientErased:
			_, err = tx.Exec(ctx, `
				UPDATE reception.patient_directory
				SET full_name_enc = NULL,
					email_enc = NULL,
					phone_enc = NULL,
					date_of_birth_enc = NULL,
					email_bidx = NULL,
					erased = TRUE,
					erased_at = $2,
					version = $3
				WHERE patient_id = $1 AND version < $3
			`, e.PatientID.String(), e.ErasedAt, pe.StreamVersion)
			return err
		}
		return nil
	})
}
