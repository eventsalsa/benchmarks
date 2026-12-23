package projections

import (
	"context"

	"eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "clinicqueue.dev/backend/internal/component/reception/domain/events/v1"
	recpersistence "clinicqueue.dev/backend/internal/component/reception/infra/persistence"
)

type KioskCredentialsProjection struct {
	codec *recpersistence.RedactedCodec
}

func NewKioskCredentialsProjection(codec *recpersistence.RedactedCodec) *KioskCredentialsProjection {
	return &KioskCredentialsProjection{codec: codec}
}

func (p *KioskCredentialsProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	decoded, err := p.codec.DecodeOne(ctx, pe)
	if err != nil {
		return err
	}
	switch ev := decoded.(type) {
	case eventsv1.KioskCredentialIssued:
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.kiosk_credentials
				(credential_id, kiosk_id, location_id, secret_hash, key_version, issued_at, version)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (credential_id) DO UPDATE
			SET kiosk_id = EXCLUDED.kiosk_id, location_id = EXCLUDED.location_id,
				secret_hash = EXCLUDED.secret_hash, key_version = EXCLUDED.key_version,
				issued_at = EXCLUDED.issued_at, version = EXCLUDED.version
			WHERE reception.kiosk_credentials.version < EXCLUDED.version`,
			ev.CredentialID, ev.KioskID, ev.LocationID, ev.SecretHash, ev.KeyVersion, ev.IssuedAt, pe.StreamVersion)
		return err
	case eventsv1.KioskCredentialRotated:
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.kiosk_credentials
				(credential_id, kiosk_id, location_id, secret_hash, key_version, issued_at, rotated_at, version)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			ON CONFLICT (credential_id) DO UPDATE
			SET kiosk_id = EXCLUDED.kiosk_id, location_id = EXCLUDED.location_id,
				secret_hash = EXCLUDED.secret_hash, key_version = EXCLUDED.key_version,
				rotated_at = EXCLUDED.rotated_at, version = EXCLUDED.version
			WHERE reception.kiosk_credentials.version < EXCLUDED.version`,
			ev.CredentialID, ev.KioskID, ev.LocationID, ev.SecretHash, ev.KeyVersion, ev.RotatedAt, ev.RotatedAt, pe.StreamVersion)
		return err
	default:
		return nil
	}
}

var _ postgres.Projection = (*KioskCredentialsProjection)(nil)
