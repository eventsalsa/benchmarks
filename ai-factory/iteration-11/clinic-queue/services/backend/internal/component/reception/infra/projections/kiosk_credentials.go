package projections

import (
	"context"
	"fmt"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// KioskCredentialsProjection maintains reception.kiosk_credentials inline in the write transaction.
type KioskCredentialsProjection struct {
	codec *persistence.EventCodec
}

// NewKioskCredentialsProjection constructs KioskCredentialsProjection.
func NewKioskCredentialsProjection(codec *persistence.EventCodec) *KioskCredentialsProjection {
	return &KioskCredentialsProjection{codec: codec}
}

// Name returns the projection name used by choreography tracing.
func (p *KioskCredentialsProjection) Name() string { return "kiosk_credentials" }

// Handle applies kiosk credential events to reception.kiosk_credentials.
func (p *KioskCredentialsProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	switch pe.EventType {
	case "KioskCredentialIssued", "KioskCredentialVerified", "KioskCredentialRevoked":
	default:
		return nil
	}
	ev, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return fmt.Errorf("kiosk_credentials projection decode: %w", err)
	}
	switch e := ev.(type) {
	case eventsv1.KioskCredentialIssued:
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.kiosk_credentials (
				credential_id, patient_id, token_hash, status, version, issued_at, expires_at
			) VALUES ($1, $2, $3, 'active', $4, $5, $6)
			ON CONFLICT (credential_id) DO UPDATE SET
				token_hash = EXCLUDED.token_hash,
				status = 'active',
				version = EXCLUDED.version,
				expires_at = EXCLUDED.expires_at
			WHERE reception.kiosk_credentials.version < EXCLUDED.version
		`, e.CredentialID, e.PatientID, e.TokenHash, pe.StreamVersion, e.IssuedAt, e.ExpiresAt)
		return err

	case eventsv1.KioskCredentialVerified:
		_, err = tx.Exec(ctx, `
			UPDATE reception.kiosk_credentials
			SET verified_at = $2, version = $3
			WHERE credential_id = $1 AND version < $3
		`, e.CredentialID, e.VerifiedAt, pe.StreamVersion)
		return err

	case eventsv1.KioskCredentialRevoked:
		_, err = tx.Exec(ctx, `
			UPDATE reception.kiosk_credentials
			SET status = 'revoked', revoked_at = $2, version = $3
			WHERE credential_id = $1 AND version < $3
		`, e.CredentialID, e.RevokedAt, pe.StreamVersion)
		return err
	}
	return nil
}

var _ cqrspostgres.Projection = (*KioskCredentialsProjection)(nil)
