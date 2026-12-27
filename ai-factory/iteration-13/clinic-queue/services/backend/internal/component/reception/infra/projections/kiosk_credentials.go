package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/store"

	eventsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/domain/events/v1"
	"github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
)

// KioskCredentials maintains the inline reception.kiosk_credentials read model.
type KioskCredentials struct {
	codec *persistence.EventCodec
}

var _ cqrspostgres.Projection = (*KioskCredentials)(nil)

// NewKioskCredentials constructs the kiosk_credentials inline projection.
func NewKioskCredentials(codec *persistence.EventCodec) *KioskCredentials {
	return &KioskCredentials{codec: codec}
}

// Handle applies KioskCredential events inline inside the write transaction.
func (p *KioskCredentials) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error { //nolint:gocritic // hugeParam: matches cqrspostgres.Projection
	ev, err := p.codec.DecodeSingle(ctx, tx, pe)
	if err != nil {
		return err
	}
	switch e := ev.(type) {
	case eventsv1.KioskCredentialIssued:
		_, err = tx.Exec(ctx, `
			INSERT INTO reception.kiosk_credentials (
				credential_id, patient_id, verifier_hash, status, failed_attempts, expires_at, issued_at, stream_version
			) VALUES ($1, $2, $3, 'active', 0, $4, $5, $6)
			ON CONFLICT (credential_id) DO UPDATE SET
				verifier_hash = EXCLUDED.verifier_hash,
				status = 'active',
				failed_attempts = 0,
				expires_at = EXCLUDED.expires_at,
				issued_at = EXCLUDED.issued_at,
				stream_version = EXCLUDED.stream_version
			WHERE reception.kiosk_credentials.stream_version < EXCLUDED.stream_version
		`, e.CredentialID, e.PatientID, e.VerifierHash, e.ExpiresAt.UTC(), e.IssuedAt.UTC(), pe.StreamVersion)
	case eventsv1.KioskCredentialVerified:
		_, err = tx.Exec(ctx, `
			UPDATE reception.kiosk_credentials
			SET failed_attempts = 0, stream_version = $2
			WHERE credential_id = $1 AND stream_version < $2
		`, e.CredentialID, pe.StreamVersion)
	case eventsv1.KioskCredentialVerificationFailed:
		_, err = tx.Exec(ctx, `
			UPDATE reception.kiosk_credentials
			SET failed_attempts = $2, stream_version = $3
			WHERE credential_id = $1 AND stream_version < $3
		`, e.CredentialID, e.FailedAttempts, pe.StreamVersion)
	case eventsv1.KioskCredentialRevoked:
		_, err = tx.Exec(ctx, `
			UPDATE reception.kiosk_credentials
			SET status = 'revoked', revoked_reason = $2, revoked_at = $3, stream_version = $4
			WHERE credential_id = $1 AND stream_version < $4
		`, e.CredentialID, e.Reason, e.RevokedAt.UTC(), pe.StreamVersion)
	default:
		return nil
	}
	if err != nil {
		return fmt.Errorf("project kiosk_credentials %s: %w", pe.EventType, err)
	}
	return nil
}
