package projections

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/encryption/envelope"
	encryptionpostgres "eventsalsa.dev/encryption/postgres"
	"eventsalsa.dev/store"

	eventsv1 "clinicqueue/internal/component/reception/domain/events/v1"
	"clinicqueue/internal/component/reception/infra/persistence"
)

// KioskSessionsProjection maintains reception.kiosk_sessions synchronously
// inside IssueKioskToken and RevokeKioskToken write transactions.
type KioskSessionsProjection struct {
	codec *persistence.EventCodec
	keys  *encryptionpostgres.Store
	env   *envelope.Envelope
}

// NewKioskSessionsProjection constructs the kiosk_sessions projection.
func NewKioskSessionsProjection(
	keys *encryptionpostgres.Store,
	env *envelope.Envelope,
) *KioskSessionsProjection {
	if keys == nil || env == nil {
		panic("reception projections: keys and envelope are required")
	}
	codec, err := persistence.NewEventCodec(persistence.CodecDeps{Keys: keys, Env: env})
	if err != nil {
		panic(fmt.Sprintf("reception projections: event codec: %v", err))
	}
	return &KioskSessionsProjection{codec: codec, keys: keys, env: env}
}

// Name returns the read-model name used by tracing decorators.
func (p *KioskSessionsProjection) Name() string { return "kiosk_sessions" }

// Handle applies KioskTokenIssued and KioskTokenRevoked to reception.kiosk_sessions.
func (p *KioskSessionsProjection) Handle(ctx context.Context, tx pgx.Tx, pe store.PersistedEvent) error {
	switch pe.EventType {
	case "KioskTokenIssued":
		return p.handleIssued(ctx, tx, pe)
	case "KioskTokenRevoked":
		return p.handleRevoked(ctx, tx, pe)
	default:
		return nil
	}
}

func (p *KioskSessionsProjection) handleIssued(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
) error {
	decoded, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return err
	}
	ev, ok := decoded.(eventsv1.KioskTokenIssued)
	if !ok {
		return fmt.Errorf("reception projections: unexpected event type %T", decoded)
	}
	sessions := persistence.NewSessionCache()
	defer sessions.Close()
	tokenSecretEnc, keyVersion, err := persistence.EncryptStringWithActiveKey(
		ctx,
		tx,
		p.keys,
		p.env,
		sessions,
		persistence.KioskTokenScope,
		ev.KioskID,
		ev.TokenSecret,
	)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO reception.kiosk_sessions (
			kiosk_id, token_secret_enc, token_key_version,
			active, version, issued_at, revoked_at
		)
		VALUES ($1::uuid, $2, $3, true, $4, $5, NULL)
		ON CONFLICT (kiosk_id) DO UPDATE SET
			token_secret_enc = EXCLUDED.token_secret_enc,
			token_key_version = EXCLUDED.token_key_version,
			active = true,
			version = EXCLUDED.version,
			issued_at = EXCLUDED.issued_at,
			revoked_at = NULL
		WHERE reception.kiosk_sessions.version < EXCLUDED.version
	`,
		ev.KioskID,
		[]byte(tokenSecretEnc),
		keyVersion,
		pe.StreamVersion,
		ev.IssuedAt,
	)
	return err
}

func (p *KioskSessionsProjection) handleRevoked(
	ctx context.Context,
	tx pgx.Tx,
	pe store.PersistedEvent,
) error {
	decoded, err := p.codec.DecodeOne(ctx, tx, pe)
	if err != nil {
		return err
	}
	ev, ok := decoded.(eventsv1.KioskTokenRevoked)
	if !ok {
		return fmt.Errorf("reception projections: unexpected event type %T", decoded)
	}
	if err := p.keys.DeleteKeys(ctx, tx, persistence.KioskTokenScope, ev.KioskID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		UPDATE reception.kiosk_sessions
		SET token_secret_enc = NULL,
			token_key_version = NULL,
			active = false,
			revoked_at = $2,
			version = $3
		WHERE kiosk_id = $1::uuid
			AND version < $3
	`,
		ev.KioskID,
		ev.RevokedAt,
		pe.StreamVersion,
	)
	return err
}
