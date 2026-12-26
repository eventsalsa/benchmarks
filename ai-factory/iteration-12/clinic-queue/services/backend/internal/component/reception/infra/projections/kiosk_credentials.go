package projections

import (
	"context"
	"fmt"

	"eventsalsa.dev/store"
	"github.com/jackc/pgx/v5"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// KioskCredentialsProjection maintains reception.kiosk_credentials inline within the write tx.
type KioskCredentialsProjection struct {
	codec *persistence.Codec[struct{}]
}

// NewKioskCredentialsProjection constructs a KioskCredentialsProjection using the redacted codec.
func NewKioskCredentialsProjection(redacted *persistence.Codec[struct{}]) *KioskCredentialsProjection {
	return &KioskCredentialsProjection{codec: redacted}
}

// Name returns the projection name.
func (p *KioskCredentialsProjection) Name() string {
	return "kiosk_credentials"
}

// Handle updates reception.kiosk_credentials idempotently from KioskCredential events.
func (p *KioskCredentialsProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	if pe.StreamType != domain.KioskCredentialStreamType {
		return nil
	}
	decoded, err := p.codec.Decode(ctx, struct{}{}, pe)
	if err != nil {
		return fmt.Errorf("decode kiosk credential event %s: %w", pe.EventType, err)
	}
	switch ev := decoded.(type) {
	case eventsv1.KioskCredentialIssued:
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.kiosk_credentials (
				credential_id, patient_id, token_hash, status, expires_at, issued_at, version
			) VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (credential_id) DO NOTHING
		`, ev.CredentialID.String(), ev.PatientID.String(), ev.TokenHash, domain.CredentialStatusActive, ev.ExpiresAt.UTC(), ev.IssuedAt.UTC(), pe.StreamVersion)
		return err
	case eventsv1.KioskCredentialVerified:
		_, err = tx.Exec(ctx, `
			UPDATE reception.kiosk_credentials SET verified_at = $2, version = $3
			WHERE credential_id = $1 AND version < $3
		`, ev.CredentialID.String(), ev.VerifiedAt.UTC(), pe.StreamVersion)
		return err
	case eventsv1.KioskCredentialRevoked:
		_, err = tx.Exec(ctx, `
			UPDATE reception.kiosk_credentials SET status = $2, revoked_at = $3, version = $4
			WHERE credential_id = $1 AND version < $4
		`, ev.CredentialID.String(), domain.CredentialStatusRevoked, ev.RevokedAt.UTC(), pe.StreamVersion)
		return err
	default:
		return nil
	}
}
