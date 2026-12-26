package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	v1 "github.com/clinic-queue/backend/internal/component/reception/domain/events/v1"
	"github.com/clinic-queue/backend/internal/component/reception/infra/persistence"
)

// KioskCredentialsProjection updates reception.kiosk_credentials inline inside the write tx.
func KioskCredentialsProjection(crypto *persistence.CryptoDeps, fc *persistence.Codec[*persistence.SessionCache]) cqrspostgres.Projection {
	return cqrspostgres.ProjectionFunc(func(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
		if pe.StreamType != persistence.StreamTypeKioskCredential {
			return nil
		}
		sc := crypto.NewSessionCache(tx)
		defer sc.Close()

		ev, err := fc.Decode(ctx, sc, pe)
		if err != nil {
			return fmt.Errorf("kiosk_credentials: decode %s: %w", pe.EventType, err)
		}

		switch e := ev.(type) {
		case v1.KioskCredentialIssued:
			secretEnc, kv, err := sc.EncryptBytes(ctx, persistence.KeyScopeKioskCredential, e.CredentialID.String(), "kc.secret", []byte(e.SecretMaterial))
			if err != nil {
				return err
			}
			bidx := crypto.Hasher.Hash(e.SecretMaterial)
			_, err = tx.Exec(ctx, `
				INSERT INTO reception.kiosk_credentials (
					credential_id, kiosk_label, secret_material_enc, key_version,
					token_bidx, revoked, issued_at, version
				) VALUES ($1, $2, $3, $4, $5, FALSE, $6, $7)
				ON CONFLICT (credential_id) DO UPDATE SET
					secret_material_enc = EXCLUDED.secret_material_enc,
					key_version = EXCLUDED.key_version,
					token_bidx = EXCLUDED.token_bidx,
					version = EXCLUDED.version
				WHERE reception.kiosk_credentials.version < EXCLUDED.version
			`, e.CredentialID.String(), e.KioskLabel, secretEnc, kv, bidx, e.IssuedAt, pe.StreamVersion)
			return err

		case v1.KioskCredentialRotated:
			secretEnc, kv, err := sc.EncryptBytes(ctx, persistence.KeyScopeKioskCredential, e.CredentialID.String(), "kc.secret", []byte(e.SecretMaterial))
			if err != nil {
				return err
			}
			bidx := crypto.Hasher.Hash(e.SecretMaterial)
			_, err = tx.Exec(ctx, `
				UPDATE reception.kiosk_credentials
				SET secret_material_enc = $2,
					key_version = $3,
					token_bidx = $4,
					rotated_at = $5,
					version = $6
				WHERE credential_id = $1 AND version < $6
			`, e.CredentialID.String(), secretEnc, kv, bidx, e.RotatedAt, pe.StreamVersion)
			return err

		case v1.KioskCredentialRevoked:
			_, err = tx.Exec(ctx, `
				UPDATE reception.kiosk_credentials
				SET token_bidx = NULL,
					revoked = TRUE,
					revoke_reason = $2,
					revoked_at = $3,
					version = $4
				WHERE credential_id = $1 AND version < $4
			`, e.CredentialID.String(), e.Reason, e.RevokedAt, pe.StreamVersion)
			return err
		}
		return nil
	})
}
