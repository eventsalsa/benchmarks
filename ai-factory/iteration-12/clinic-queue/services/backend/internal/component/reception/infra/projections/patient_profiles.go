// Package projections implements inline cqrspostgres.Projection read models for reception.
package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/encryption/hash"
	encryptionpg "eventsalsa.dev/encryption/postgres"
	snapshotpg "eventsalsa.dev/snapshot/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// PatientProfilesProjection maintains reception.patient_profiles inline within the write tx.
type PatientProfilesProjection struct {
	codec         *persistence.EventCodec
	snapshotStore *snapshotpg.Store
	hasher        *hash.HMACHasher
}

// NewPatientProfilesProjection constructs a PatientProfilesProjection.
func NewPatientProfilesProjection(codec *persistence.EventCodec, snapshotStore *snapshotpg.Store, hasher *hash.HMACHasher) *PatientProfilesProjection {
	return &PatientProfilesProjection{
		codec:         codec,
		snapshotStore: snapshotStore,
		hasher:        hasher,
	}
}

// Name returns the projection name.
func (p *PatientProfilesProjection) Name() string {
	return "patient_profiles"
}

// Handle processes PatientRegistered and PatientPersonalDataErased events atomically in tx.
func (p *PatientProfilesProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.StreamType != domain.PatientStreamType {
		return nil
	}
	sessions := persistence.NewSessionCache(p.codec.KeyStore(), p.codec.Envelope())
	defer sessions.Close()
	dep := persistence.FieldDep{DB: tx, Sessions: sessions}

	decoded, err := p.codec.InnerCodec().Decode(ctx, dep, pe)
	if err != nil {
		return fmt.Errorf("decode patient event %s: %w", pe.EventType, err)
	}

	switch ev := decoded.(type) {
	case eventsv1.PatientRegistered:
		pid := ev.PatientID.String()
		fullNameCT, err := persistence.EncryptRawString(ctx, dep, pid, ev.FullName, []byte("reception:profile:"+pid+":full_name"))
		if err != nil {
			return fmt.Errorf("encrypt profile full_name: %w", err)
		}
		var emailCT, phoneCT []byte
		if ev.Email != nil && *ev.Email != "" {
			emailCT, err = persistence.EncryptRawString(ctx, dep, pid, *ev.Email, []byte("reception:profile:"+pid+":email"))
			if err != nil {
				return fmt.Errorf("encrypt profile email: %w", err)
			}
		}
		if ev.Phone != nil && *ev.Phone != "" {
			phoneCT, err = persistence.EncryptRawString(ctx, dep, pid, *ev.Phone, []byte("reception:profile:"+pid+":phone"))
			if err != nil {
				return fmt.Errorf("encrypt profile phone: %w", err)
			}
		}
		emailBidx := persistence.EmailBlindIndex(p.hasher, ev.Email)
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.patient_profiles (
				patient_id, full_name_ct, email_ct, phone_ct, email_bidx, erased, registered_at, version
			) VALUES ($1, $2, $3, $4, $5, FALSE, $6, $7)
			ON CONFLICT (patient_id) DO UPDATE SET
				full_name_ct = EXCLUDED.full_name_ct,
				email_ct = EXCLUDED.email_ct,
				phone_ct = EXCLUDED.phone_ct,
				email_bidx = EXCLUDED.email_bidx,
				erased = FALSE,
				registered_at = EXCLUDED.registered_at,
				version = EXCLUDED.version
			WHERE reception.patient_profiles.version < EXCLUDED.version
		`, ev.PatientID.String(), fullNameCT, emailCT, phoneCT, emailBidx, ev.RegisteredAt.UTC(), pe.StreamVersion)
		if err != nil {
			return fmt.Errorf("upsert patient_profiles: %w", err)
		}
		return nil

	case eventsv1.PatientPersonalDataErased:
		pid := ev.PatientID.String()
		if err := p.codec.KeyStore().DestroyKeys(ctx, tx, persistence.PatientPIIScope, pid); err != nil {
			return fmt.Errorf("destroy patient_pii keys: %w", err)
		}
		if err := p.snapshotStore.Delete(ctx, tx, domain.PatientStreamType, pid); err != nil {
			return fmt.Errorf("delete patient snapshot: %w", err)
		}
		_, err := tx.Exec(ctx, `
			UPDATE reception.patient_profiles SET
				full_name_ct = NULL,
				email_ct = NULL,
				phone_ct = NULL,
				email_bidx = NULL,
				erased = TRUE,
				erased_at = $2,
				version = $3
			WHERE patient_id = $1 AND version < $3
		`, pid, ev.ErasedAt.UTC(), pe.StreamVersion)
		if err != nil {
			return fmt.Errorf("scrub patient_profiles: %w", err)
		}
		return nil
	default:
		return nil
	}
}

// KeyStore exposes the encryption key store (used for post-commit cache invalidation checks).
func (p *PatientProfilesProjection) KeyStore() *encryptionpg.Store {
	return p.codec.KeyStore()
}
